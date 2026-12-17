---
description: "Task list for Nâng cấp v2"
---

# Tasks: Nâng cấp v2

**Input**: Design documents from `specs/001-v2-upgrade/`
**Tests**: bắt buộc theo constitution (nguyên tắc V).

## Phase 1: Setup

- [x] T001 Khởi tạo spec-kit (`specify init --here --integration claude`), viết `.specify/memory/constitution.md`

## Phase 2: Foundational (kênh dữ liệu mới)

- [x] T002 Host tạo kênh `control` và `file` cạnh `input` trong `host/session.go`
- [x] T003 Client nhận kênh theo `label`, vẫn chạy với host cũ chỉ có `input` trong `host/web/signal.js`
- [x] T004 [P] Tách giao diện tính năng mới vào `host/web/features.js`, thêm mục menu trong `host/web/index.html`, `host/web/style.css`

**Checkpoint**: kết nối như cũ, có thêm hai kênh mở.

## Phase 3: User Story 1 - Tự kết nối lại (P1) 🎯 MVP

- [x] T005 [US1] Vòng kết nối lại 5 lần + lớp phủ "Đang kết nối lại" + nút Huỷ trong `host/web/app.js`, `host/web/index.html`
- [x] T006 [US1] Phân biệt ngắt chủ động và mất kết nối; giữ chế độ điều khiển, gửi lại chất lượng/màn hình sau khi vào lại
- [x] T007 [US1] Kiểm thử trình duyệt: đóng kết nối giữa chừng → video chạy lại trong `host/e2e/browser.mjs`

## Phase 4: User Story 2 - Clipboard (P1)

- [x] T008 [P] [US2] Interface clipboard + theo dõi thay đổi, chống gửi vòng trong `host/clipboard.go`
- [x] T009 [P] [US2] Clipboard Windows (user32/kernel32) trong `host/clipboard_windows.go`
- [x] T010 [P] [US2] Clipboard giả trong bộ nhớ trong `host/clipboard_other.go`
- [x] T011 [US2] Tin nhắn `clip` hai chiều trong `host/control.go`
- [x] T012 [US2] Bảng Clipboard, thông báo, nút chép/gửi trong `host/web/features.js`
- [x] T013 [US2] Kiểm thử Go (`host/v2_test.go`) và trình duyệt cho clipboard hai chiều

## Phase 5: User Story 3 - Chất lượng & màn hình (P2)

- [x] T014 [P] [US3] Viết lại seq/timestamp RTP liên tục qua các lần chạy ffmpeg trong `host/rtpseq.go` + unit test
- [x] T015 [US3] Khởi động lại capture với cấu hình mới, quay về cấu hình cũ nếu ffmpeg lỗi trong `host/session.go`
- [x] T016 [P] [US3] Liệt kê màn hình trong `host/monitors_windows.go`, `host/monitors_other.go`; `SetMonitor` cho chuột trong `host/input.go`, `host/input_windows.go`
- [x] T017 [US3] Tin nhắn `quality`, `monitor`, `info` trong `host/control.go`
- [x] T018 [US3] Menu Chất lượng (4 mức) và Màn hình trong `host/web/features.js`
- [x] T019 [US3] Kiểm thử Go: đổi chất lượng, video tiếp tục với seq liên tục; kiểm thử trình duyệt: video vẫn chạy sau khi đổi

## Phase 6: User Story 4 - Gửi file (P2)

- [x] T020 [P] [US4] Bộ nhận file: làm sạch tên, chống ghi đè, `.part`, giới hạn 4 GiB trong `host/filerecv.go` + unit test
- [x] T021 [US4] Nối bộ nhận vào kênh `file`, xoá file dở khi kênh đóng trong `host/session.go`; cờ `-files-dir` trong `host/main.go`
- [x] T022 [US4] Nút Gửi file, chia khối 64 KB, kiểm soát `bufferedAmount`, tiến trình trong `host/web/features.js`
- [x] T023 [US4] Kiểm thử trình duyệt: gửi file, so nội dung trên máy tính

## Phase 7: Polish

- [x] T024 [P] Cập nhật `README.md` (tính năng, cách dùng, cờ mới)
- [x] T025 `go vet ./...`, `go test ./...`, build Windows `GOOS=windows go build`
- [x] T026 Đồng bộ giao diện sang app Flutter (CI tự chép `host/web` → `mobile/assets/web`, không cần sửa)

## Dependencies

- Phase 2 trước mọi user story. US1 độc lập. US2, US3, US4 cùng dùng `control.go`/`features.js` nên làm tuần tự US2 → US3 → US4.
- T014 trước T015; T020 trước T021.
