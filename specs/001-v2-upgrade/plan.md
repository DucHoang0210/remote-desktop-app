# Implementation Plan: Nâng cấp v2

**Branch**: `claude/project-thread-ptcl1y` | **Date**: 2026-12-17 | **Spec**: [spec.md](./spec.md)

## Summary

Thêm 4 tính năng vào bản hiện có: tự kết nối lại (chỉ phía điện thoại), đồng bộ clipboard chữ,
đổi chất lượng/màn hình khi đang xem, gửi file điện thoại → máy tính. Máy tính mở thêm hai kênh
dữ liệu WebRTC (`control`, `file`) bên cạnh kênh `input` cũ; ffmpeg được khởi động lại với cấu
hình mới trên cùng track video, số thứ tự/timestamp RTP được viết lại cho liền mạch.

## Technical Context

**Language/Version**: Go 1.24 (host), JavaScript ES modules (web client), Dart/Flutter (vỏ app, không đổi)

**Primary Dependencies**: Pion WebRTC v4, golang.org/x/sys/windows, ffmpeg 6+ (ddagrab)

**Storage**: file trong `%USERPROFILE%\Downloads\RemoteDesktop` (đổi bằng cờ `-files-dir`); localStorage phía điện thoại

**Testing**: `go test ./...` (unit + WebRTC viewer bằng Go + Chrome headless qua `host/e2e/browser.mjs`)

**Target Platform**: Windows 10/11 x64 (host); Chrome/Safari/WebView trên Android, iOS (client)

**Project Type**: desktop host + mobile web client

**Performance Goals**: đổi cấu hình ≤ 3 s; clipboard ≤ 1 s; truyền file ≥ 3 MB/s trong LAN

**Constraints**: không cgo, không bộ đệm video thêm, kênh input không bị chặn bởi file

**Scale/Scope**: 1 người xem tại một thời điểm

## Constitution Check

| Nguyên tắc | Đánh giá |
|---|---|
| I. Không cần máy chủ riêng | ✅ Mọi thứ mới đi trên kênh WebRTC sẵn có, không thêm dịch vụ |
| II. Bảo mật mặc định | ✅ Kênh mới nằm trong kết nối đã xác thực; giới hạn clipboard 1 MB, file 4 GB, làm sạch tên file, không ghi ra ngoài thư mục đích |
| III. Độ trễ thấp | ✅ Kênh `file` riêng có kiểm soát `bufferedAmount`; không thêm bộ đệm video; đổi cấu hình không cần kết nối lại |
| IV. Một giao diện | ✅ Chỉ sửa `host/web/`; Flutter tự lấy bản mới khi build |
| V. Có kiểm thử | ✅ Unit test + mở rộng `TestLANSignaling` và `TestBrowserEndToEnd`; clipboard/màn hình có bản giả trên Linux |

Re-check sau thiết kế: không có vi phạm.

## Project Structure

### Documentation (this feature)

```text
specs/001-v2-upgrade/
├── plan.md  research.md  data-model.md  quickstart.md  tasks.md
├── contracts/datachannels.md
└── checklists/requirements.md
```

### Source Code (repository root)

```text
host/
├── session.go            # thêm kênh control/file, khởi động lại capture
├── capture.go            # (không đổi tham số ffmpeg)
├── rtpseq.go             # MỚI: viết lại seq/timestamp RTP qua các lần khởi động lại ffmpeg
├── control.go            # MỚI: xử lý tin nhắn kênh control (quality, monitor, clip)
├── filerecv.go           # MỚI: nhận file, làm sạch tên, chống ghi đè
├── clipboard.go          # MỚI: interface + theo dõi thay đổi
├── clipboard_windows.go  # MỚI: clipboard Windows (user32/kernel32)
├── clipboard_other.go    # MỚI: clipboard giả trong bộ nhớ (kiểm thử)
├── monitors_*.go         # MỚI: liệt kê màn hình
├── input*.go             # SetMonitor cho chuột theo màn hình đang xem
├── host_test.go, v2_test.go
├── e2e/browser.mjs       # thêm bước kiểm thử clipboard, chất lượng, file, kết nối lại
└── web/
    ├── signal.js         # nhận nhiều kênh theo label
    ├── app.js            # kết nối lại, menu mới
    ├── features.js       # MỚI: clipboard, chất lượng, màn hình, gửi file
    ├── index.html, style.css
```

**Structure Decision**: giữ cấu trúc hiện có (một gói Go `host`, giao diện trong `host/web`), thêm file theo tính năng.

## Complexity Tracking

Không có.
