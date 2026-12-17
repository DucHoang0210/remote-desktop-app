# Research: Nâng cấp v2

## R1. Đổi chất lượng/màn hình không cần kết nối lại
- **Decision**: dừng ffmpeg cũ, chạy ffmpeg mới với tham số mới, tiếp tục ghi vào cùng `TrackLocalStaticRTP`; viết lại sequence number và timestamp RTP để nối tiếp (seq +1, timestamp + 1 khung).
- **Rationale**: ffmpeg không đổi bitrate/màn hình khi đang chạy. Mỗi lần chạy ffmpeg chọn seq/timestamp ngẫu nhiên; nếu không viết lại, trình duyệt coi gói mới là gói cũ/mất gói và đứng hình. Khung đầu của ffmpeg mới là keyframe kèm SPS/PPS nên trình duyệt giải mã được độ phân giải mới.
- **Alternatives**: renegotiate SDP với track mới (chậm, phức tạp, cần tín hiệu lại); dùng bộ mã hoá trong Go (cần cgo).

## R2. Clipboard Windows không cgo
- **Decision**: gọi `user32` (OpenClipboard, GetClipboardData(CF_UNICODETEXT), SetClipboardData, GetClipboardSequenceNumber) và `kernel32` (GlobalAlloc/Lock/Unlock) qua `x/sys/windows`; theo dõi bằng `GetClipboardSequenceNumber` mỗi 300 ms.
- **Rationale**: không cần cửa sổ ẩn hay message loop; 300 ms đủ cho mục tiêu ≤ 1 s.
- **Alternatives**: `AddClipboardFormatListener` (cần cửa sổ + message loop).
- Tránh gửi vòng: khi điện thoại ghi clipboard, máy tính nhớ chữ đó và không gửi ngược lại.

## R3. Đọc clipboard trên điện thoại
- **Decision**: không tự đọc; người dùng dán vào ô chữ trong bảng Clipboard rồi bấm Gửi. Chép vào điện thoại bằng `navigator.clipboard.writeText` trong sự kiện chạm, dự phòng `document.execCommand('copy')`.
- **Rationale**: iOS Safari/WebView chỉ cho đọc clipboard với thao tác người dùng và hiện hộp xác nhận.

## R4. Truyền file
- **Decision**: kênh WebRTC `file` có thứ tự, tin nhắn chữ `start`/`end` + khối nhị phân 64 KB; điện thoại chờ khi `bufferedAmount` > 1 MB (sự kiện `bufferedamountlow`, ngưỡng 256 KB). Máy tính ghi vào `*.part`, đổi tên khi đủ byte.
- **Rationale**: tách kênh để không chặn input; 64 KB nằm trong giới hạn tin nhắn SCTP của mọi trình duyệt.

## R5. Tự kết nối lại
- **Decision**: phía điện thoại; khi `connectionState` là `failed`/`closed` hoặc `disconnected` quá 4 giây, hoặc kênh input đóng mà người dùng không bấm ngắt → gọi lại `connect()` tối đa 5 lần, nghỉ 1..5 giây. Sau khi vào lại, gửi lại lựa chọn chất lượng/màn hình.
- **Rationale**: máy tính đã hỗ trợ "người xem mới thay người cũ", nên không cần đổi giao thức.
