package ob11

// APICaller 保留旧的底层调用接口。新代码优先使用带上下文的 Call。
type APICaller interface {
	CallApi(APIRequest) (APIResponse, error)
}

type Driver interface {
	start(*Service) (func() error, error)
}
