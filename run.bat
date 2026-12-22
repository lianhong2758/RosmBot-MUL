go version
go env -w GOPROXY=https://goproxy.cn,direct
go mod tidy
if "%~1"=="" (
    go build
) else (
    go build -ldflags "-X github.com/lianhong2758/RosmBot-MUL/kanban.Version=%~1"
)
pause