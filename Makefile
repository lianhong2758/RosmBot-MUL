NAME=RosmBot-MUL
EXE_NAME=${NAME}exe
PROTOPATH=server/mys/proto
KANBANPATH=kanban
VERSION ?=
ifneq ($(strip $(VERSION)),)
VERSION_FLAGS = -ldflags "-X github.com/lianhong2758/RosmBot-MUL/kanban.Version=$(VERSION)"
endif

build:
	@echo "build!"
	@go version
	@go env -w GOPROXY=https://goproxy.cn,direct
	@go mod tidy
	@go install github.com/tc-hib/go-winres@latest
	@cd ${KANBANPATH} &&  go-winres make
	@go build $(VERSION_FLAGS)
	@cd ${KANBANPATH} && del *.syso
	@echo "Done!"
	
build_proto:
	@echo "build_proto!"
	@cd ${PROTOPATH} && protoc --go_out=. --go_opt=paths=source_relative *.proto