package usecase

import (
	"encoding/json"
	"log"

	"escalator/entity"
	"escalator/output"
)

// 画面へ届ける知らせの形。中身は output と同じ
type Message = output.Message

// 画面へ知らせを送る道具
type Notifier interface {
	Send(Message)
}

// 担当者向け、または起票した人向けに、画面へ知らせを送る
// 知らせの送り先が無いときは、何もしない
func publish(notices Notifier, staff bool, applicantID string, payload any) {
	if notices == nil {
		return
	}
	body, err := json.Marshal(payload)
	if err != nil {
		//中身を文字にできない知らせは、画面へ送らずに記録だけ残す
		log.Printf("画面への知らせを作れませんでした: %v", err)
		return
	}
	notices.Send(Message{Staff: staff, ApplicantID: applicantID, Body: body})
}

// 管理者の画面へ知らせを送る
func publishAdmins(notices Notifier, payload any) {
	if notices == nil {
		return
	}
	body, err := json.Marshal(payload)
	if err != nil {
		log.Printf("画面への知らせを作れませんでした: %v", err)
		return
	}
	notices.Send(Message{Admins: true, Body: body})
}

// 特定の一人の画面へ知らせを送る
// 送り先が無い、または相手の番号が空なら、何もしない
func publishUser(notices Notifier, userID string, payload any) {
	if notices == nil || userID == "" {
		return
	}
	body, err := json.Marshal(payload)
	if err != nil {
		log.Printf("画面への知らせを作れませんでした: %v", err)
		return
	}
	notices.Send(Message{UserID: userID, Body: body})
}

// 知らせに載せるチケットの見た目を作る
// 顧客名とプランは、チケット本体には無いので呼び出し側が渡す
func ticketView(ticket entity.Ticket, customerName, plan string) map[string]any {
	return map[string]any{
		"id":             ticket.ID,
		"title":          ticket.Title,
		"severity":       ticket.Severity,
		"status":         ticket.Status,
		"priority_score": ticket.PriorityScore,
		"created_at":     ticket.CreatedAt,
		"customer_name":  customerName,
		"plan":           plan,
	}
}
