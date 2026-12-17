# Remote Desktop App

Điều khiển máy tính Windows từ xa bằng điện thoại (Android, iPhone), qua mạng Wi‑Fi hoặc từ bất cứ đâu qua Internet. Không cần Chrome Remote Desktop, không cần VPS hay tên miền.

**Tính năng**
- Xem màn hình mượt, độ trễ thấp: H.264 nén bằng card đồ hoạ (NVIDIA, Intel, AMD, nếu không có thì dùng CPU), truyền trực tiếp giữa hai thiết bị bằng WebRTC.
- Điều khiển chuột kiểu bàn di chuột (trackpad) hoặc chạm trực tiếp; cuộn hai ngón; phóng to bằng hai ngón.
- Bàn phím điện thoại (gõ được tiếng Việt), thanh phím đặc biệt: Esc, Tab, Ctrl, Alt, Shift, Win, mũi tên, F1 đến F12, Copy, Paste, Alt+Tab...
- Kết nối bằng **ID + mật khẩu** từ bất cứ đâu, hoặc bằng **địa chỉ IP** trong cùng mạng Wi‑Fi.
- **Đồng bộ clipboard** (chữ) hai chiều giữa máy tính và điện thoại.
- **Gửi file** từ điện thoại sang máy tính (lưu vào `Downloads\RemoteDesktop`).
- **Đổi chất lượng hình** (Tiết kiệm, Cân bằng, Cao, Tối đa) và **chọn màn hình** khi máy có nhiều màn hình, ngay lúc đang xem.
- **Tự kết nối lại** khi mạng chập chờn (ví dụ chuyển từ Wi‑Fi sang 4G).
- Tự chạy khi bật máy.

## 1. Cài trên máy tính Windows

1. Tải `remote-desktop-windows.zip` ở trang [Releases, bản "latest"](../../releases/tag/latest) và giải nén vào một thư mục, ví dụ `C:\RemoteDesktop`.
2. Cần **ffmpeg 6.0 trở lên** (bản "full", ví dụ từ [gyan.dev](https://www.gyan.dev/ffmpeg/builds/)). Cách đơn giản nhất: chép `ffmpeg.exe` vào cùng thư mục với `remote-desktop-host.exe`. Kiểm tra bằng lệnh `ffmpeg -h filter=ddagrab`.
3. Chạy `start.bat`. Cửa sổ sẽ hiện:
   ```
   ID máy tính:  123 456 789
   Mật khẩu:     abcd2345ef
   ```
   Lần đầu, Windows có thể hỏi về tường lửa: chọn **Cho phép** (Allow).
4. Muốn phần mềm tự chạy khi bật máy: chạy `install-autostart.bat` (gỡ bằng `uninstall-autostart.bat`).

ID và mật khẩu được lưu ở `%APPDATA%\RemoteDesktopApp\config.json`, giữ nguyên giữa các lần chạy. Đổi mật khẩu: `remote-desktop-host.exe -password MatKhauMoi123`.

> Tự build thay vì tải: cài Go rồi chạy `windows\build.bat`, hoặc `cd host` rồi `go run .`

## 2. Cài trên điện thoại

**Android:** tải `remote-desktop.apk` ở [Releases](../../releases/tag/latest), mở file để cài (cho phép "cài ứng dụng không rõ nguồn gốc" khi được hỏi).

**iPhone:** Apple không cho cài app ngoài App Store nếu không có tài khoản nhà phát triển, nên có 3 cách:
1. **Web app (dễ nhất, khuyên dùng):** mở `https://duchoang0210.github.io/remote-desktop-app/` bằng Safari, bấm nút Chia sẻ, chọn **Thêm vào Màn hình chính**. Lần đầu cần bật GitHub Pages: vào repo **Settings > Pages**, mục **Source** chọn **GitHub Actions**.
2. **Cài file IPA:** tải `remote-desktop-unsigned.ipa` ở Releases, cài bằng [Sideloadly](https://sideloadly.io/) hoặc AltStore với Apple ID miễn phí (phải cài lại sau 7 ngày).
3. **Có máy Mac:** mở `mobile/ios` bằng Xcode, chọn tài khoản của bạn ở mục Signing rồi bấm Run.

Android cũng dùng được cách web app (mở bằng Chrome, chọn "Thêm vào màn hình chính").

## 3. Sử dụng

Trong app bấm **Thêm máy tính**, nhập ID (hoặc địa chỉ IP nếu cùng Wi‑Fi) và mật khẩu, rồi bấm **Kết nối**. Nút ☰ ở góc phải mở menu: bàn phím, đổi chế độ, toàn màn hình, thống kê, ngắt kết nối.

| Cử chỉ | Chế độ Trackpad (mặc định) | Chế độ Chạm |
|---|---|---|
| Chạm 1 ngón | Click trái | Click trái tại chỗ chạm |
| Kéo 1 ngón | Di chuyển con trỏ | Kéo thả (giữ chuột trái) |
| Chạm, rồi chạm giữ và kéo | Kéo thả | |
| Chạm giữ | | Click phải |
| Chạm 2 ngón | Click phải | Click phải |
| Kéo 2 ngón | Cuộn | Cuộn (khi đang phóng to thì di chuyển khung nhìn) |
| Chụm/mở 2 ngón | Phóng to, thu nhỏ | Phóng to, thu nhỏ |

Nút Ctrl, Alt, Shift, Win trên thanh phím là phím "dính": bấm Ctrl rồi gõ `c` sẽ thành Ctrl+C.

Các mục khác trong menu ☰:
- **📋 Clipboard:** khi bạn copy chữ trên máy tính, điện thoại hiện thông báo "Đã nhận clipboard", chạm vào để chép vào điện thoại. Muốn gửi chữ sang máy tính: dán vào ô "Gửi chữ sang máy tính", bấm Gửi, rồi Ctrl+V trên máy tính.
- **🎚 Chất lượng, màn hình:** chọn Tiết kiệm khi dùng 4G yếu, Tối đa khi cùng mạng Wi‑Fi. Máy có nhiều màn hình thì chọn màn hình ở đây. Không cần kết nối lại.
- **📁 Gửi file sang máy tính:** chọn một hoặc nhiều file (ảnh, tài liệu, tối đa 4 GB mỗi file). File lưu vào `Downloads\RemoteDesktop` trên máy tính; trùng tên thì tự thêm `(1)`, `(2)`.

Mất mạng giữa chừng, app tự kết nối lại tối đa 5 lần và giữ nguyên lựa chọn chất lượng. Nếu một điện thoại khác kết nối vào máy tính, điện thoại cũ sẽ được báo và không tự kết nối lại.

## 4. Tuỳ chọn của phần mềm máy tính

| Cờ | Mặc định | Ý nghĩa |
|---|---|---|
| `-password` | | Đặt mật khẩu mới (ít nhất 8 ký tự) và lưu lại |
| `-fps` | `60` | Số khung hình mỗi giây |
| `-bitrate` | `8000` | Bitrate (kbps). Mạng 4G yếu thì giảm xuống 3000 |
| `-encoder` | `auto` | `nvenc` (NVIDIA), `qsv` (Intel), `amf` (AMD), `x264` (CPU) |
| `-monitor` | `0` | Màn hình thứ mấy (0 là màn hình chính) |
| `-addr` | `:8080` | Cổng web cho kết nối trong mạng LAN |
| `-no-remote` | | Chỉ cho kết nối trong mạng LAN |
| `-files-dir` | `Downloads\RemoteDesktop` | Thư mục lưu file gửi từ điện thoại |
| `-broker` | `wss://broker.emqx.io:8084/mqtt` | Máy chủ trung gian để hai bên tìm thấy nhau |

Ví dụ: `remote-desktop-host.exe -fps 30 -bitrate 4000`

## 5. Khắc phục sự cố

- **Điện thoại báo "Máy tính không phản hồi":** kiểm tra phần mềm trên máy tính đang chạy và cửa sổ có dòng `connected to relay`; kiểm tra lại ID, mật khẩu; giờ trên điện thoại và máy tính phải đúng.
- **Kết nối được nhưng không có hình ("mạng chặn"):** một số mạng 4G hoặc mạng công ty không cho kết nối trực tiếp. Cách xử lý: (1) thêm máy chủ TURN miễn phí vào `config.json` (ví dụ tạo tài khoản ở [Metered](https://www.metered.ca/stun-turn) hoặc [Cloudflare Realtime](https://developers.cloudflare.com/realtime/turn/), rồi thêm `{"urls": ["turn:..."], "username": "...", "credential": "..."}` vào mục `iceServers`), hoặc (2) cài [Tailscale](https://tailscale.com/) miễn phí trên cả máy tính và điện thoại, rồi kết nối bằng địa chỉ IP `100.x.x.x` của máy tính.
- **Vào bằng IP trong mạng LAN không được:** dùng địa chỉ dạng `192.168.x.x` (xem bằng lệnh `ipconfig`), không dùng `169.254.x.x`. Cho phép phần mềm qua tường lửa Windows.
- **Không điều khiển được cửa sổ chạy quyền Administrator, hoặc màn hình đen khi có hộp thoại UAC / màn hình khoá:** chạy phần mềm bằng "Run as administrator". Màn hình khoá và hộp thoại UAC là màn hình bảo mật của Windows, phần mềm thường không quay được.
- **Hình bị giật:** bật thống kê (menu ☰), giảm `-fps` hoặc `-bitrate`.

## Bảo mật

- Tin nhắn thiết lập kết nối qua máy chủ trung gian công cộng được **mã hoá đầu cuối** (AES‑256‑GCM, khoá tạo từ ID và mật khẩu bằng PBKDF2), máy chủ trung gian không đọc được và không ai giả mạo được nếu không có mật khẩu.
- Hình ảnh và thao tác điều khiển đi trực tiếp giữa điện thoại và máy tính, được WebRTC mã hoá (DTLS‑SRTP).
- Hãy dùng mật khẩu ngẫu nhiên mặc định hoặc mật khẩu dài; không chia sẻ ID và mật khẩu.

## Cấu trúc mã nguồn

```
host/            Phần mềm máy tính (Go)
  main.go        Khởi động, máy chủ web LAN
  session.go     WebRTC: video, các kênh dữ liệu, đổi cấu hình khi đang xem
  control.go     Kênh "control": chất lượng, màn hình, clipboard
  filerecv.go    Nhận file từ điện thoại
  clipboard*.go  Clipboard Windows (và bản giả để kiểm thử)
  rtpseq.go      Giữ video liền mạch khi ffmpeg khởi động lại
  capture.go     Lệnh ffmpeg quay màn hình, chọn bộ mã hoá
  remote.go      Kết nối qua Internet bằng máy chủ trung gian MQTT
  secure.go      Mã hoá tin nhắn
  input*.go      Điều khiển chuột, bàn phím (SendInput của Windows)
  web/           Giao diện điện thoại (HTML/JS), dùng chung cho web app và app Flutter
  e2e/           Kiểm thử tự động bằng Chrome
mobile/          App Flutter (Android, iOS) chạy giao diện web/ bên trong
windows/         Script chạy, tự khởi động, build
.github/         Tự động build APK, IPA, file .exe và đăng web app
specs/           Tài liệu spec-kit: spec, plan, tasks cho từng tính năng
.specify/        Cấu hình spec-kit (constitution ở .specify/memory/constitution.md)
```

**Phát triển tính năng mới bằng [spec-kit](https://github.com/github/spec-kit):** mở Claude Code trong thư mục repo và dùng lần lượt `/speckit-specify <mô tả tính năng>`, `/speckit-plan`, `/speckit-tasks`, `/speckit-implement`. Ví dụ đã làm: [`specs/001-v2-upgrade`](specs/001-v2-upgrade/spec.md).

**Phát triển:** `cd host && go test ./...` (cần ffmpeg; để chạy cả kiểm thử trình duyệt: `cd host/e2e && npm install`). App Flutter: chạy `mobile/tool/sync_web.sh` (hoặc `sync_web.bat`) rồi `flutter run` trong `mobile/`.

**Nâng cấp sau này:** khi có VPS, tự dựng máy chủ MQTT (ví dụ Mosquitto) và TURN (coturn) rồi trỏ `-broker` và `iceServers` vào đó; thêm tài khoản người dùng, âm thanh, gửi file từ máy tính sang điện thoại.
