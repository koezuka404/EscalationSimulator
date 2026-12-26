package router

import (
	"github.com/labstack/echo/v4"

	"escalator/controller"
	"escalator/middleware"
	"escalator/websocket"
)

// 起動確認。ログインは求めない
func Health(e *echo.Echo, api *controller.HealthAPI) {
	e.GET("/api/health", api.Show)
}

// 顧客の一覧、登録、更新。どれもログインが必要
func Customers(e *echo.Echo, api *controller.CustomerAPI, require echo.MiddlewareFunc) {
	e.GET("/admin/customers", api.List, require)
	e.POST("/admin/customers", api.Create, require)
	e.PUT("/admin/customers/:id", api.Update, require)
}

// 利用者の一覧、担当者の登録、結びつけ、停止、再開、削除、役割の変更
// どれもログインが必要
func Users(e *echo.Echo, api *controller.UserAPI, require echo.MiddlewareFunc) {
	e.GET("/api/users", api.List, require)
	e.POST("/api/users", api.CreateAgent, require)
	e.PATCH("/api/users/:id", api.LinkCustomer, require)
	e.POST("/api/users/:id/suspend", api.Suspend, require)
	e.POST("/api/users/:id/resume", api.Resume, require)
	e.POST("/api/users/:id/delete", api.Delete, require)
	e.PATCH("/api/users/:id/role", api.ChangeRole, require)
}

// チケットの一覧、詳細、起票、完了、緊急度の変更、待ちへの戻し、対応メモ
// どれもログインが必要。起票と緊急度の変更は、続けて送りすぎないように回数も数える
func Tickets(e *echo.Echo, api *controller.TicketAPI, limits *middleware.Limiter, require echo.MiddlewareFunc) {
	e.GET("/api/tickets", api.ListMine, require)
	e.GET("/api/tickets/:id", api.Show, require)
	e.POST("/api/tickets", api.Create, require, limits.CreateTicket)
	e.POST("/api/tickets/:id/close", api.Close, require)
	e.POST("/api/tickets/:id/escalate", api.Escalate, require, limits.ChangeSeverity)
	e.POST("/api/tickets/:id/release", api.Release, require)
	e.POST("/api/tickets/:id/comments", api.AddNote, require)
}

// 担当者の稼働の切り替え。ログインが必要
func Agent(e *echo.Echo, api *controller.AgentAPI, require echo.MiddlewareFunc) {
	e.PATCH("/api/agent/status", api.Update, require)
}

// デモの開始と停止。ログインが必要。開始は続けて送りすぎないように回数も数える
func Demo(e *echo.Echo, api *controller.DemoAPI, limits *middleware.Limiter, require echo.MiddlewareFunc) {
	e.POST("/api/admin/demo/start", api.Start, require, limits.StartDemo)
	e.POST("/api/admin/demo/stop", api.Stop, require)
}

// 管理者のチケット検索。ログインが必要
func AdminTickets(e *echo.Echo, api *controller.AdminTicketAPI, require echo.MiddlewareFunc) {
	e.GET("/api/admin/tickets", api.Search, require)
}

// 管理者向けの現場の数字。ログインが必要
func Dashboard(e *echo.Echo, api *controller.DashboardAPI, require echo.MiddlewareFunc) {
	e.GET("/api/admin/dashboard", api.Show, require)
}

// 画面へ知らせを届ける接続。ここではログインの確認を付けない
func Live(e *echo.Echo, hub *websocket.Hub) {
	e.GET("/ws", hub.Serve)
}

// 待ち順の一覧と引き取り。ログインが必要。引き取りは続けて送りすぎないように回数も数える
func Queue(e *echo.Echo, api *controller.QueueAPI, limits *middleware.Limiter, require echo.MiddlewareFunc) {
	e.GET("/api/queue", api.List, require)
	e.POST("/api/queue/claim", api.Claim, require, limits.Claim)
}

// 今ログインしている人。ログインが必要
func Me(e *echo.Echo, api *controller.MeAPI, require echo.MiddlewareFunc) {
	e.GET("/api/me", api.Show, require)
}

// 会員登録、ログイン、ログアウト、ログイン用トークンの再発行
// 登録とログインは回数を数える
// ログアウトと再発行は、別のサイトから送られていないかを確かめる
func Auth(e *echo.Echo, api *controller.AuthAPI, limits *middleware.Limiter, csrf echo.MiddlewareFunc) {
	e.POST("/api/auth/register", api.Register, limits.Register)
	e.POST("/api/auth/login", api.Login, limits.Login)
	e.POST("/api/auth/logout", api.Logout, csrf)
	e.POST("/api/auth/refresh", api.Refresh, limits.Refresh, csrf)
}
