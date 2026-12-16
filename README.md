# Remote Desktop App

Ứng dụng điều khiển máy tính Windows từ xa bằng điện thoại (iPhone, Android), không phụ thuộc Chrome Remote Desktop.

## Kế hoạch

1. **Bản chạy thử truyền màn hình trong mạng Wi‑Fi** (đang làm): phần mềm Windows quay màn hình và gửi video qua WebRTC, trang web test xem màn hình và đo độ trễ.
2. Điều khiển chuột, bàn phím từ điện thoại.
3. App Flutter cho iPhone và Android.
4. Kết nối qua Internet từ bất cứ đâu.

## Bước 1: chạy thử trên máy Windows

### Cần có
- **Go** 1.22 trở lên.
- **ffmpeg 6.0 trở lên**, bản "full" có `ddagrab` (ví dụ bản của gyan.dev hoặc BtbN). Kiểm tra: `ffmpeg -h filter=ddagrab` phải hiện thông tin bộ lọc.

### Chạy
```powershell
cd host
go run .
```
Màn hình console sẽ in ra địa chỉ (ví dụ `http://192.168.1.10:8080`) và **mã PIN**. Mở địa chỉ đó bằng Safari hoặc trình duyệt trên điện thoại (cùng mạng Wi‑Fi), nhập PIN và bấm **Kết nối**.

Lần đầu chạy, Windows có thể hỏi cho phép qua tường lửa: hãy chọn cho phép trong mạng riêng (Private).

### Tuỳ chọn
| Cờ | Mặc định | Ý nghĩa |
|---|---|---|
| `-addr` | `:8080` | Cổng web |
| `-pin` | ngẫu nhiên | Mã PIN cố định |
| `-fps` | `60` | Số khung hình mỗi giây |
| `-bitrate` | `8000` | Bitrate (kbps) |
| `-encoder` | `auto` | `nvenc` (NVIDIA), `qsv` (Intel), `amf` (AMD), `x264` (CPU) |
| `-monitor` | `0` | Màn hình thứ mấy |
| `-source` | `screen` | `test` để phát hình mẫu thay vì màn hình |

Ví dụ: `go run . -pin 123456 -fps 30 -bitrate 5000`

### Cách hoạt động
- ffmpeg dùng `ddagrab` (Desktop Duplication API) để quay màn hình, nén H.264 bằng card đồ hoạ nếu có (tự dò NVIDIA, Intel, AMD, nếu không có thì dùng CPU), cấu hình độ trễ thấp (không B-frame, CBR, bộ đệm nhỏ).
- ffmpeg gửi gói RTP vào cổng UDP nội bộ, phần mềm Go (thư viện Pion) chuyển tiếp các gói đó sang điện thoại qua WebRTC.
- Trang web bật chế độ phát ngay khi nhận khung hình và hiện thống kê: FPS, bitrate, RTT, bộ đệm, thời gian giải mã.

### Kiểm thử (máy nào có ffmpeg cũng chạy được)
```
cd host
go test ./...
```
