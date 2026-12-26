set -e
sh ui/build.sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o tmp/BlockClicker.exe .
GOOS=windows CGO_ENABLED=0 go build -o tmp/bc-console.exe .
