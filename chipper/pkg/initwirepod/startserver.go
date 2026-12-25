package initwirepod

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	chipperpb "github.com/digital-dream-labs/api/go/chipperpb"
	"github.com/digital-dream-labs/api/go/jdocspb"
	"github.com/digital-dream-labs/api/go/tokenpb"
	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/mdnshandler"
	chipperserver "github.com/kercre123/wire-pod/chipper/pkg/servers/chipper"
	jdocsserver "github.com/kercre123/wire-pod/chipper/pkg/servers/jdocs"
	tokenserver "github.com/kercre123/wire-pod/chipper/pkg/servers/token"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	wpweb "github.com/kercre123/wire-pod/chipper/pkg/wirepod/config-ws"
	wp "github.com/kercre123/wire-pod/chipper/pkg/wirepod/preqs"
	sdkWeb "github.com/kercre123/wire-pod/chipper/pkg/wirepod/sdkapp"
	"github.com/soheilhy/cmux"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

var voiceProcessor *wp.Server

var (
	chipperMu      sync.Mutex
	chipperClosers []func()
	chipperDone    chan struct{}
)

// serveOk answers the robot's conn check on the TLS listener (8084 for 2.0.1
// firmware). Marking presence here mirrors connCheck in wirepod/sdkapp: that
// one is registered on the port 80 mux, which StartSDKApp skips on android/ios,
// so without this a phone-hosted pod never records that its robot is alive and
// the home page's "active" chip stays unreachable forever.
func serveOk(w http.ResponseWriter, r *http.Request) {
	vars.MarkBotSeenByIP(vars.HostOnly(r.RemoteAddr))
	fmt.Fprintf(w, "ok")
}

func httpServe(l net.Listener) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/ok:80", serveOk)
	mux.HandleFunc("/ok", serveOk)
	s := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	return s.Serve(l)
}

func logPanic(method string, r interface{}) error {
	logger.Println("gRPC: panic in " + method + ": " + fmt.Sprint(r) + "\n" + string(debug.Stack()))
	return status.Error(codes.Internal, "internal error")
}

func recoverUnary(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = logPanic(info.FullMethod, r)
		}
	}()
	return handler(ctx, req)
}

func recoverStream(srv interface{}, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = logPanic(info.FullMethod, r)
		}
	}()
	return handler(srv, ss)
}

func grpcServe(l net.Listener, p *wp.Server) error {
	return NewGRPCServer(p).Serve(l)
}

func NewGRPCServer(p *wp.Server) *grpc.Server {
	srv := grpc.NewServer(
		grpc.Creds(cmuxTLSCreds{}),
		grpc.ChainUnaryInterceptor(recoverUnary),
		grpc.ChainStreamInterceptor(recoverStream),
	)
	reflection.Register(srv)

	s, _ := chipperserver.New(
		chipperserver.WithIntentProcessor(p),
		chipperserver.WithKnowledgeGraphProcessor(p),
		chipperserver.WithIntentGraphProcessor(p),
	)

	tokenServer := tokenserver.NewTokenServer()
	jdocsServer := jdocsserver.NewJdocsServer()

	chipperpb.RegisterChipperGrpcServer(srv, s)
	jdocspb.RegisterJdocsServer(srv, jdocsServer)
	tokenpb.RegisterTokenServer(srv, tokenServer)
	return srv
}

func BeginWirepodSpecific(sttInitFunc func() error, sttHandlerFunc interface{}, voiceProcessorName string) error {
	logger.Init()

	// begin wirepod stuff
	vars.Init()
	var err error
	voiceProcessor, err = wp.New(sttInitFunc, sttHandlerFunc, voiceProcessorName)
	wpweb.SttInitFunc = sttInitFunc
	// Let the config web UI stop the robot servers (used by Reset Settings)
	// without importing this package and creating a cycle.
	wpweb.StopServerFunc = StopServer
	go sdkWeb.BeginServer()
	http.HandleFunc("/api-chipper/", ChipperHTTPApi)
	if err != nil {
		return err
	}
	return nil
}

func StartFromProgramInit(sttInitFunc func() error, sttHandlerFunc interface{}, voiceProcessorName string) {
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		os.Setenv("DEBUG_LOGGING", "true")
		// Default to whisper.cpp on mobile, but honor an explicit STT_SERVICE
		// already set by the caller (e.g. the Android launcher).
		if os.Getenv("STT_SERVICE") == "" {
			os.Setenv("STT_SERVICE", "whisper.cpp")
		}
	}
	err := BeginWirepodSpecific(sttInitFunc, sttHandlerFunc, voiceProcessorName)
	if err != nil {
		// This used to print "wire-pod is not setup", which sent everyone
		// hunting for a setup problem when the real cause was often something
		// unrelated (e.g. a missing speech model). Report the actual reason and
		// still bring up the config web server so the user can fix it in the UI.
		logger.Println("================================================================")
		logger.Println("WIRE-POD FAILED TO START FULLY")
		logger.Println("Reason: " + err.Error())
		logger.Println("The setup page is still available - open it to fix or reconfigure.")
		logger.Println("================================================================")
		wpweb.StartWebServer()
		return
	}

	if !vars.Config().PastInitialSetup {
		logger.Println("Wire-pod needs initial setup: open http://<phone-ip>:8080 to configure it.")
		logger.Println("Robot connection stays unavailable until setup is completed.")
		wpweb.StartWebServer()
		return
	}

	if (vars.Config().STT.Service == "vosk" || vars.Config().STT.Service == "whisper.cpp") && vars.Config().STT.Language == "" {
		logger.Println("Setup is incomplete: STT service is '" + vars.Config().STT.Service +
			"' but no language is selected. Restarting setup at http://<phone-ip>:8080.")
		vars.UpdateConfig(func(c *vars.APIConfig) {
			c.PastInitialSetup = false
		})
		wpweb.StartWebServer()
		return
	}

	if unavailable, reason := vars.SttUnavailable(); unavailable {
		// Voice is down but the pod is healthy. Say so plainly instead of letting
		// a speech failure be mistaken for a broken server or network.
		logger.Println("----------------------------------------------------------------")
		logger.Println("Wire-pod IS running. Voice recognition is disabled (non-fatal).")
		logger.Println("Reason: " + reason)
		logger.Println("----------------------------------------------------------------")
	}
	go StartChipper()
	reportStartupStatus()
	// main thread is configuration ws
	wpweb.StartWebServer()
}

// reportStartupStatus prints an unambiguous summary of what came up, so a
// failing robot connection can be diagnosed from the log alone. The single most
// common misdiagnosis this prevents is "activation failed" being read as a
// network problem when port 8084 simply never opened.
func reportStartupStatus() {
	cfg := vars.Config()
	logger.Println("================ STARTUP STATUS ================")
	logger.Println("Setup complete:      yes")
	logger.Println("Escape pod (EPConfig): " + yesNo(cfg.Server.EPConfig))
	if cfg.Server.EPConfig {
		logger.Println("Listening on:        8084 (robot/2.0.1 TLS)")
		logger.Println("Advertising:         escapepod.local via mDNS")
	} else {
		logger.Println("Listening on:        " + cfg.Server.Port)
		logger.Println("Advertising:         nothing (EPConfig off - Vector cannot find this pod)")
	}
	if unavailable, reason := vars.SttUnavailable(); unavailable {
		logger.Println("Voice recognition:   DISABLED - " + reason)
	} else {
		logger.Println("Voice recognition:   ready")
	}
	logger.Println("Web setup page:      http://" + vars.GetOutboundIP().String() + ":" + vars.WebPort)
	logger.Println("=================================================")
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func StopServer() {
	mdnshandler.StopmDNS()
	chipperMu.Lock()
	closers := chipperClosers
	done := chipperDone
	chipperClosers = nil
	chipperDone = nil
	chipperMu.Unlock()
	for _, c := range closers {
		c()
	}
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		logger.Println("Timed out waiting for chipper server to stop")
	}
}

func RestartServer() {
	StopServer()
	go StartChipper()
}

func loadChipperCert(cfg vars.APIConfig) (tls.Certificate, error) {
	var certPub, certPriv []byte
	var err error
	switch {
	case cfg.Server.EPConfig && (runtime.GOOS == "android" || runtime.GOOS == "ios"):
		certPub, _ = os.ReadFile(vars.AndroidPath + "/static/epod/ep.crt")
		certPriv, err = os.ReadFile(vars.AndroidPath + "/static/epod/ep.key")
	case cfg.Server.EPConfig:
		certPub, _ = os.ReadFile("./epod/ep.crt")
		certPriv, err = os.ReadFile("./epod/ep.key")
	case runtime.GOOS == "android" || runtime.GOOS == "ios":
		certPub, _ = os.ReadFile(vars.AndroidPath + "/wire-pod/certs/cert.crt")
		certPriv, err = os.ReadFile(vars.AndroidPath + "/wire-pod/certs/cert.key")
	default:
		certPub, _ = os.ReadFile("../certs/cert.crt")
		certPriv, err = os.ReadFile("../certs/cert.key")
	}
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(certPub, certPriv)
}

func StartChipper() {
	cfg := vars.Config()
	// mDNS is what advertises escapepod.local to the robot. Gate it on the same
	// EPConfig flag that opens port 8084, and include android: previously this
	// was "GOOS != android", so on a phone the announcement depended on the
	// launcher starting it unconditionally — escapepod.local could advertise
	// while nothing was actually listening on 8084, which made failures very
	// hard to read. One flag now controls both, so they can never disagree.
	if cfg.Server.EPConfig {
		go mdnshandler.PostmDNS()
	} else {
		logger.Println("escapepod.local NOT advertised: EPConfig is off (enable 'escape pod' in setup)")
	}
	cert, err := loadChipperCert(cfg)
	if err != nil {
		logger.Println("wire-pod is not setup (couldn't load chipper cert): ", err)
		return
	}

	logger.Println("Initiating TLS listener, cmux, gRPC handler, and REST handler")
	tlsConf := &tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientAuth:   tls.RequestClientCert,
	}
	var ports []string
	if runtime.GOOS == "android" && cfg.Server.Port == "443" {
		logger.Println("not starting chipper at port 443 because android")
	} else {
		ports = append(ports, cfg.Server.Port)
	}
	if cfg.Server.EPConfig && os.Getenv("NO8084") != "true" {
		ports = append(ports, "8084")
	}

	var muxes []cmux.CMux
	var closers []func()
	closeAll := func() {
		for _, c := range closers {
			c()
		}
	}
	for _, port := range ports {
		if port == "8084" {
			logger.Println("Starting chipper server at port 8084 for 2.0.1 compatibility")
		} else {
			logger.Println("Starting chipper server at port " + port)
		}
		l, err := tls.Listen("tcp", ":"+port, tlsConf)
		if err != nil {
			logger.Println("Error starting chipper server at port "+port+": ", err)
			closeAll()
			return
		}
		m := cmux.New(l)
		go grpcServe(m.Match(cmux.HTTP2()), voiceProcessor)
		go httpServe(m.Match(cmux.HTTP1Fast()))
		muxes = append(muxes, m)
		closers = append(closers, m.Close, func() { l.Close() })
	}
	if len(muxes) == 0 {
		logger.Println("No chipper ports to serve")
		return
	}

	done := make(chan struct{})
	chipperMu.Lock()
	chipperClosers = closers
	chipperDone = done
	chipperMu.Unlock()

	fmt.Println("\033[33m\033[1mwire-pod started successfully!\033[0m")

	var wg sync.WaitGroup
	for _, m := range muxes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.Serve()
		}()
	}
	wg.Wait()
	logger.Println("Stopping chipper server")
	close(done)
}
