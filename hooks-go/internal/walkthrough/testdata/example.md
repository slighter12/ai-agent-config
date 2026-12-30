---
subtitle: How a POST /orders request becomes a stored order or a backorder
lang: zh-Hant
date: 2026-12-30
mode: Diff
depth: guided
repo: shop
branch: feat/cancel-by-zero
commit: 0123456789abcdef0123456789abcdef01234567
worktree: clean
range: 89abcdef0123456789abcdef0123456789abcdef...0123456789abcdef0123456789abcdef01234567
source: Go net/http ServeMux | https://pkg.go.dev/net/http#ServeMux | 2026-12-30
---
# Order intake

這份導覽說明一筆訂單從進入 handler 到寫入資料庫的路徑。

## 重點摘要

- [stated] `qty: 0` 代表取消，不是錯誤。`internal/order/handler.go:3`
- [inferred] backorder 不會重試，因為沒有 consumer 讀它。
- [unverified] 外部庫存服務的逾時來自模型記憶。

## 背景脈絡 {.fold}

訂單服務的目的，是讓**下單**和**庫存**分開失敗。

> 設計文件寫明：庫存不足時不拒絕訂單。

## 邏輯流程

```flow
@caption: 主要路徑
entry: POST /orders
handler*: 驗證 body
service: 計算價格
persistence: 寫入 orders
```

```diagram
@caption: 庫存決定訂單走向
handler* 0,0 handler
reserve 1,0 預留庫存並寫入稽核紀錄
back 1,1 backorder
store 2,0 persistence
handler -> reserve: in stock
handler --> back: 缺貨
reserve -> store
store --> reserve: retry
```

### 1. handler：驗證 body {.step .changed}

解析 JSON 並拒絕負數。`internal/order/handler.go:2`

```go
if req.Qty < 0 {
	return fmt.Errorf("qty %d: %w", req.Qty, ErrInvalid)
}
```

### 2. service：計算價格 {.step}

價格在預留之後才計算。

## 變更語意

| Step | Before | After | Reaches |
| --- | --- | --- | --- |
| handler | rejected qty 0 | accepts qty 0 as a cancel | `internal/order/handler.go:1` reads qty |

## 各階段延遲

```bars
@caption: persistence 佔最多時間
@unit: ms
@source: docs/bench.md:1
handler: 3
reserve: 11
persistence*: 42
```

## 自我檢查

```quiz
[
  {
    "q": "qty 為 0 時 handler 回傳什麼？",
    "choices": ["400 with a body", "204 and a cancel", "500 and a retry"],
    "answer": 1,
    "why": "handler 把 qty 0 視為取消：internal/order/handler.go:3。"
  }
]
```
