package mybase

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	GinKeyRedisLockKey = "gin_key_redis_lock_key" //string
	GinKeyRedisLockCnt = "gin_key_redis_lock_cnt" //int64
	GinKeyRedisLockTtl = "gin_key_redis_lock_ttl" //time.Duration
)

type HelpRedisConcurrent interface {
	RedisAcquireConcurrent(key string, limit int64, duration time.Duration) bool
	RedisReleaseConcurrent(key string)
}

var (
	helpWall HelpRedisConcurrent
)

func InitGinMidW(wall HelpRedisConcurrent) {
	helpWall = wall
}

func Abort(ctx *gin.Context, code int32) {
	AbortEx(ctx, code, nil, "")
}

func AbortWithMsg(ctx *gin.Context, code int32, msg string) {
	AbortEx(ctx, code, nil, msg)
}

func AbortWithData(ctx *gin.Context, code int32, data any) {
	AbortEx(ctx, code, data, "")
}

func AbortEx(ctx *gin.Context, code int32, data any, msg string) {
	if ctx == nil {
		return
	}
	//ctx.AbortWithStatusJSON(http.StatusOK, gin.H{"code": code, "data": data, "msg": msg})
	ctx.Abort()
	ctx.PureJSON(http.StatusOK, gin.H{"code": code, "data": data, "msg": msg})
}

func EasyGet(ctx *gin.Context, key string, output any) bool {
	dataI, ok := ctx.Get(key)
	if !ok {
		return false
	}
	SameTransfer(dataI, output)
	return true
}

func CrossMidW(ctx *gin.Context) {
	w := ctx.Writer
	method := ctx.Request.Method
	origin := ctx.Request.Header.Get("Origin") //请求头部
	if origin != "" {
		//接收客户端发送的origin （重要！）
		ctx.Header("Access-Control-Allow-Origin", "*")
		//服务器支持的所有跨域请求的方法
		ctx.Header("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE, PATCH")
		//允许跨域设置可以返回其他字段，可以自定义字段
		ctx.Header("Access-Control-Allow-Headers", "Authorization, Content-Length, X-CSRF-Token, Token,session")
		w.Header().Add("Access-Control-Allow-Headers", "utc")
		w.Header().Add("Access-Control-Allow-Headers", "nonce")
		w.Header().Add("Access-Control-Allow-Headers", "sign")
		w.Header().Add("Access-Control-Allow-Headers", "token")
		w.Header().Add("Access-Control-Allow-Headers", "uid")
		w.Header().Add("Access-Control-Allow-Headers", "curtime")

		// 允许浏览器（客户端）可以解析的头部 （重要）
		ctx.Header("Access-Control-Expose-Headers", "Content-Length, Access-Control-Allow-Origin, Access-Control-Allow-Headers")
		//设置缓存时间
		ctx.Header("Access-Control-Max-Age", "172800")
		//允许客户端传递校验信息比如 cookie (重要)
		ctx.Header("Access-Control-Allow-Credentials", "true")
	}

	//允许类型校验
	if method == http.MethodOptions {
		ctx.AbortWithStatus(http.StatusNoContent)
		return
	}

	ctx.Next()
}

type CustomKey func(ctx *gin.Context) string

// 并发数限制中间件：同时最多允许 limit 个在途请求进入（默认 10），请求结束后释放槽位
func RedisConcurrentMidW(ctx *gin.Context) {
	key := ctx.GetString(GinKeyRedisLockKey)
	if key == "" {
		key = "concurrent-" + ctx.Request.Method + "-" + ctx.Request.RequestURI + "-" + ctx.ClientIP()
	}
	limit := ctx.GetInt64(GinKeyRedisLockCnt)
	if limit <= 0 {
		limit = 10
	}
	duration := ctx.GetDuration(GinKeyRedisLockTtl)
	if duration <= 0 {
		duration = time.Minute
	}

	if helpWall == nil {
		Abort(ctx, WGErrorDataBase)
		return
	}

	if !helpWall.RedisAcquireConcurrent(key, limit, duration) {
		Abort(ctx, WGErrorBusy)
		return
	}
	defer helpWall.RedisReleaseConcurrent(key)
	ctx.Next()
}

// 并发数限制中间件（固定 key）
func GetRedisConcurrentMidW(key string, limit int64, ttl time.Duration) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Set(GinKeyRedisLockKey, key)
		ctx.Set(GinKeyRedisLockCnt, limit)
		ctx.Set(GinKeyRedisLockTtl, ttl)
		RedisConcurrentMidW(ctx)
	}
}

// 并发数限制中间件（自定义 key）
func GetRedisConcurrentCustomMidW(f CustomKey, limit int64, ttl time.Duration) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		newKey := f(ctx)
		if newKey == "" {
			Abort(ctx, WGFail)
			return
		}
		ctx.Set(GinKeyRedisLockKey, newKey)
		ctx.Set(GinKeyRedisLockCnt, limit)
		ctx.Set(GinKeyRedisLockTtl, ttl)
		RedisConcurrentMidW(ctx)
	}
}
