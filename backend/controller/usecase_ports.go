package controller

import (
	"context"

	"escalator/entity"
	"escalator/output"
)

//controller が呼ぶ処理の形だけを書く
//中身は usecase 側にあり、ここでは「何を渡して何が返るか」だけを決める

// 会員登録。名前、メール、パスワードを渡すと、作った利用者が返る
type signUpUsecase interface {
	Execute(ctx context.Context, name, email, password string) (entity.User, error)
}

// ログイン。メールとパスワードを渡すと、トークンと利用者の組が返る
type logInUsecase interface {
	Execute(ctx context.Context, email, password string) (output.LoginResult, error)
}

// ログアウト。再ログイン用トークンを渡すと、そのログインを無効にする
type logOutUsecase interface {
	Execute(ctx context.Context, refreshToken string) error
}

// ログイン用トークンの再発行。再ログイン用トークンを渡すと、新しい組が返る
type refreshUsecase interface {
	Execute(ctx context.Context, refreshToken string) (output.LoginResult, error)
}

// 今ログインしている人。Authorization の文字列を渡すと、その利用者が返る
type currentUserUsecase interface {
	Execute(ctx context.Context, authorization string) (entity.User, error)
}

// 顧客の一覧、登録、更新
type customersUsecase interface {
	List(ctx context.Context, authorization string) ([]entity.Customer, error)
	Create(ctx context.Context, authorization, name string, plan entity.Plan, slaMinutes int) (entity.Customer, error)
	Update(ctx context.Context, authorization, id, name string, plan entity.Plan, slaMinutes int) (entity.Customer, error)
}

// 管理者のチケット検索。状態、緊急度、顧客、担当者で絞り込む
type searchTicketsUsecase interface {
	Execute(ctx context.Context, authorization, status string, severity int, customerID, assigneeID string) ([]output.FoundTicket, error)
}

// チケットの起票
type createTicketUsecase interface {
	Execute(ctx context.Context, authorization, title, description, category string, severity int) (entity.Ticket, error)
}

// チケットの完了。終了コメントも渡す
type closeTicketUsecase interface {
	Execute(ctx context.Context, authorization, ticketID, comment string) (entity.Ticket, error)
}

// 緊急度の変更。理由と新しい緊急度を渡す
type changeSeverityUsecase interface {
	Execute(ctx context.Context, authorization, ticketID, reason string, severity int) (entity.Ticket, error)
}

// 担当を外して待ちに戻す
type returnTicketUsecase interface {
	Execute(ctx context.Context, authorization, ticketID string) (entity.Ticket, error)
}

// 申請者の自分のチケット一覧
type listMyTicketsUsecase interface {
	Execute(ctx context.Context, authorization string) ([]output.MyTicket, error)
}

// チケット1件の詳細
type showTicketUsecase interface {
	Execute(ctx context.Context, authorization, ticketID string) (output.TicketDetail, error)
}

// 対応メモの追加
type addWorkNoteUsecase interface {
	Execute(ctx context.Context, authorization, ticketID, body string) (output.SavedWorkNote, error)
}

// 待ち順の一覧
type listWaitingUsecase interface {
	Execute(ctx context.Context, authorization string) ([]output.WaitingTicket, error)
}

// 待ち順の先頭を1件引き取る
type claimTicketUsecase interface {
	Execute(ctx context.Context, authorization string) (entity.Ticket, error)
}

// 担当者の稼働の切り替え。相手の番号と、新しい状態の文字列を渡す
type changeAgentStatusUsecase interface {
	Execute(ctx context.Context, authorization, targetID, rawStatus string) (output.AgentStatus, error)
}

// 管理者向けの現場の数字
type showDashboardUsecase interface {
	Execute(ctx context.Context, authorization string) (output.Dashboard, error)
}

// 申請者を顧客に結びつける
type linkApplicantUsecase interface {
	Execute(ctx context.Context, authorization, userID, customerID string) (entity.User, error)
}

// 担当者の登録
type createAgentUsecase interface {
	Execute(ctx context.Context, authorization, name, email, password string) (entity.User, error)
}

// 利用者の一覧
type listUsersUsecase interface {
	Execute(ctx context.Context, authorization string) ([]entity.User, error)
}

// 利用者の停止
type suspendUserUsecase interface {
	Execute(ctx context.Context, authorization, userID string) (entity.User, error)
}

// 利用者を利用中に戻す
type resumeUserUsecase interface {
	Execute(ctx context.Context, authorization, userID string) (entity.User, error)
}

// 利用者の削除
type deleteUserUsecase interface {
	Execute(ctx context.Context, authorization, userID string) (entity.User, error)
}

// 利用者の役割の変更
type changeRoleUsecase interface {
	Execute(ctx context.Context, authorization, userID, role, customerID string) (entity.User, error)
}

// デモの開始と停止
type runDemoUsecase interface {
	Start(ctx context.Context, authorization string, count, intervalSec int, distribution string) (entity.DemoRun, error)
	Stop(ctx context.Context, authorization string) (entity.DemoRun, error)
}

// データベースと待ち順の保存先が応答するかを確かめる
type checkHealthUsecase interface {
	Execute(ctx context.Context) error
}
