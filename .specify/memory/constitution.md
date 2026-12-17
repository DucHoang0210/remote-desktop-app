<!--
Sync Impact Report
- Version: (template) -> 1.0.0
- Added principles: I–V (all new), sections "Ràng buộc kỹ thuật", "Quy trình phát triển"
- Templates checked: plan-template.md (Constitution Check dùng các nguyên tắc dưới đây) ✅, spec-template.md ✅, tasks-template.md ✅
- Follow-up TODOs: none
-->
# Remote Desktop App Constitution

## Core Principles

### I. Không cần máy chủ riêng
Ứng dụng PHẢI dùng được từ bất cứ đâu mà người dùng không cần VPS, tên miền hay cấu hình router.
Tín hiệu kết nối đi qua máy chủ MQTT công cộng (hoặc HTTP trong LAN); hình ảnh, điều khiển,
clipboard và file PHẢI đi trực tiếp giữa hai thiết bị bằng WebRTC. Tính năng mới không được
thêm phụ thuộc vào dịch vụ trả phí hoặc máy chủ do dự án tự vận hành.

### II. Bảo mật mặc định
Mọi dữ liệu qua máy chủ trung gian PHẢI được mã hoá đầu cuối (khoá từ ID + mật khẩu).
Mọi kênh dữ liệu mới PHẢI chạy bên trong kết nối WebRTC đã xác thực. Dữ liệu nhận từ điện
thoại (toạ độ, phím, văn bản, tên file, kích thước) PHẢI được kiểm tra giới hạn trước khi dùng;
không được ghi file ra ngoài thư mục đích.

### III. Độ trễ thấp là ưu tiên số một
Không được thêm bộ đệm vào đường video. Thao tác chuột/phím PHẢI đi trên kênh riêng, không bị
chặn bởi truyền file hay clipboard. Thay đổi chất lượng/màn hình PHẢI áp dụng không cần kết
nối lại.

### IV. Một giao diện duy nhất, dễ cho người mới
Giao diện điện thoại nằm duy nhất ở `host/web/` và được dùng chung cho web app, app Android và
iOS. Chữ hiển thị bằng tiếng Việt, thao tác tối đa 2 lần chạm cho tính năng thường dùng. Phần
mềm máy tính chạy được bằng một file `.exe` + `ffmpeg.exe`, không cần cài đặt thêm.

### V. Có kiểm thử tự động
Mỗi tính năng PHẢI có kiểm thử Go (`go test ./...`) và, khi chạm tới giao diện, được kiểm tra
trong bài kiểm thử trình duyệt `host/e2e`. Mã riêng cho Windows PHẢI có bản thay thế cho
Linux để kiểm thử chạy được trên CI.

## Ràng buộc kỹ thuật

- Máy tính: Windows 10/11 64-bit, Go (Pion WebRTC), ffmpeg 6+ (ddagrab), không dùng cgo.
- Điện thoại: trình duyệt hiện đại / WebView (Android, iOS 15+), JavaScript thuần, không build step.
- Một người xem tại một thời điểm.

## Quy trình phát triển

- Tính năng mới đi theo spec-kit: `/speckit-specify` → `/speckit-plan` → `/speckit-tasks` → `/speckit-implement`, tài liệu trong `specs/NNN-ten-tinh-nang/`.
- CI (`.github/workflows/build.yml`) PHẢI xanh trước khi gộp vào `main`.
- README tiếng Việt PHẢI được cập nhật khi thêm tính năng người dùng nhìn thấy.

## Governance

Constitution này đứng trên mọi quy ước khác của dự án. Thay đổi cần ghi lý do trong Sync Impact
Report và tăng phiên bản (MAJOR: bỏ/đổi nguyên tắc, MINOR: thêm nguyên tắc, PATCH: sửa chữ).
Mỗi plan PHẢI có mục Constitution Check đối chiếu năm nguyên tắc trên.

**Version**: 1.0.0 | **Ratified**: 2026-12-17 | **Last Amended**: 2026-12-17
