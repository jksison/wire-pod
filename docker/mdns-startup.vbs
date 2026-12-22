' wire-pod mDNS publisher auto-start (installed by setup.bat into the
' Startup folder). Runs hidden at logon: publishes
' escapepod._app-proto._tcp / escapepod.local -> <host LAN IP>:8084 so Vector
' can discover the Docker Desktop-hosted brain across Docker's NAT.
Set shell = CreateObject("WScript.Shell")
pyPath = shell.ExpandEnvironmentStrings("%USERPROFILE%") & "\wirepod-mdns\publish.py"
shell.Run "pythonw.exe """ & pyPath & """", 0, False