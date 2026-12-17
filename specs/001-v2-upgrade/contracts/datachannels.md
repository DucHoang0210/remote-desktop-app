# Contract: kênh dữ liệu WebRTC

Máy tính tạo cả ba kênh trước khi gửi offer. Điện thoại nhận chúng qua `ondatachannel` và
phân biệt bằng `label`. Host cũ chỉ có `input`; app phải chạy được khi thiếu `control`/`file`.

## `input` (không đổi)
Xem `host/input.go`.

## `control` (JSON, có thứ tự)

Máy tính → điện thoại
```json
{"t":"info","fps":60,"kbps":8000,"monitor":0,"monitors":[{"i":0,"w":1920,"h":1080,"primary":true}],"encoder":"nvenc"}
{"t":"clip","s":"chữ trong clipboard máy tính"}
{"t":"error","message":"..."}
```
`info` gửi khi kênh mở và sau mỗi lần đổi cấu hình thành công.

Điện thoại → máy tính
```json
{"t":"quality","fps":30,"kbps":2500}
{"t":"monitor","i":1}
{"t":"clip","s":"chữ gửi sang máy tính"}
```

## `file` (có thứ tự)

Điện thoại → máy tính, từng file một:
1. chữ `{"t":"start","id":"f1","name":"anh.jpg","size":12345}`
2. các khối nhị phân (≤ 64 KB)
3. chữ `{"t":"end","id":"f1"}`

Máy tính → điện thoại
```json
{"t":"ok","id":"f1","name":"anh.jpg","path":"C:\\Users\\A\\Downloads\\RemoteDesktop\\anh.jpg"}
{"t":"error","id":"f1","message":"..."}
```
Lỗi khi: `start` khi đang nhận file khác, size > 4 GiB hoặc âm, nhận quá số byte khai báo, `end` khi thiếu byte, lỗi ghi đĩa. Kênh đóng giữa chừng → xoá file dở.
