package server

import (
	"time"

	pb "github.com/digital-dream-labs/api/go/chipperpb"
	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vtt"
)

// StreamingIntentGraph handles intent graph request streams
func (s *Server) StreamingIntentGraph(stream pb.ChipperGrpc_StreamingIntentGraphServer) error {
	recvTime := time.Now()

	req, err := stream.Recv()
	if err != nil {
		logger.Println("Intent graph stream error")
		logger.Println(err)

		return err
	}
	logger.Println("intent-graph session opened: device " + req.DeviceId + ", lang " + req.LanguageCode.String())

	if _, err = s.intentGraph.ProcessIntentGraph(
		&vtt.IntentGraphRequest{
			Time:       recvTime,
			Stream:     stream,
			Device:     req.DeviceId,
			Session:    req.Session,
			LangString: req.LanguageCode.String(),
			FirstReq:   req,
			AudioCodec: req.AudioEncoding,
			// Mode:
		},
	); err != nil {
		logger.Println("Intent graph processing error")
		logger.Println(err)
		logger.Println("intent-graph session closed after ", time.Since(recvTime).Round(time.Millisecond))
		return err
	}

	logger.Println("intent-graph session closed after ", time.Since(recvTime).Round(time.Millisecond))
	return nil
}
