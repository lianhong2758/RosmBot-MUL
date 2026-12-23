package rosm

// Set、Get 和 Delete 保护键值访问。可变值本身仍需调用方同步。
func (ctx *Ctx) Set(key string, v any) { ctx.state.Store(key, v) }

func (ctx *Ctx) Get(key string) (any, bool) { return ctx.state.Load(key) }

func (ctx *Ctx) Delete(key string) { ctx.state.Delete(key) }

func GetState[T any](ctx *Ctx, key string) (T, bool) {
	v, _ := ctx.Get(key)
	result, ok := v.(T)
	return result, ok
}

func RawEvent[T any](ctx *Ctx) (T, bool) { v, ok := ctx.Raw.(T); return v, ok }
