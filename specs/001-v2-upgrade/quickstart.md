# Quickstart: kiểm tra nâng cấp v2

```bash
cd host/e2e && npm install && cd ..
go test ./...          # unit + WebRTC (Go) + Chrome headless
```

Thử bằng tay trên Windows:
1. Build `windows\build.bat`, chạy `start.bat`, kết nối từ điện thoại.
2. **Clipboard**: copy một đoạn chữ trên máy tính → điện thoại hiện "Đã nhận clipboard"; menu ☰ → 📋 Clipboard → dán chữ → "Gửi sang máy tính" → Ctrl+V trên máy tính.
3. **Chất lượng**: menu ☰ → 🎚 Chất lượng → Tiết kiệm; bật 📊 Thống kê thấy ~30 fps.
4. **Màn hình**: với 2 màn hình, menu ☰ → 🖥 Màn hình → chọn màn hình 2.
5. **Gửi file**: menu ☰ → 📁 Gửi file → chọn ảnh → kiểm tra `Downloads\RemoteDesktop`.
6. **Kết nối lại**: tắt Wi‑Fi điện thoại vài giây (đang có 4G) → app hiện "Đang kết nối lại" rồi tự vào lại.
