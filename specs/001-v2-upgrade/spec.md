# Feature Specification: Nâng cấp v2 (clipboard, gửi file, đổi chất lượng/màn hình, tự kết nối lại)

**Feature Branch**: `claude/project-thread-ptcl1y` (spec dir `001-v2-upgrade`)

**Created**: 2026-12-17

**Status**: Implemented

**Input**: User description: "dùng spec-kit để làm tiếp và nâng cấp nó lên" — tiếp tục từ bản hiện có (xem màn hình, chuột, bàn phím, kết nối qua ID/mật khẩu hoặc IP LAN) và bổ sung các tính năng còn thiếu so với Chrome Remote Desktop.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Tự kết nối lại khi mạng chập chờn (Priority: P1)

Người dùng đang điều khiển máy tính, điện thoại chuyển từ Wi‑Fi sang 4G hoặc mất sóng vài giây.
Thay vì bị đá về màn hình chính, app hiện "Đang kết nối lại..." và tự vào lại máy tính.

**Why this priority**: Dùng điện thoại ngoài đường thì mạng rớt thường xuyên; đây là lỗi gây khó chịu nhất.

**Independent Test**: Đang xem màn hình, ép đóng kết nối WebRTC; app phải tự kết nối lại và có hình trong ≤ 15 giây.

**Acceptance Scenarios**:

1. **Given** đang xem màn hình, **When** kết nối bị mất ngoài ý muốn, **Then** app hiện lớp phủ "Đang kết nối lại (lần n/5)..." và tự kết nối lại, giữ nguyên chế độ điều khiển.
2. **Given** đang kết nối lại, **When** người dùng bấm "Huỷ", **Then** app về màn hình chính.
3. **Given** người dùng tự bấm "Ngắt kết nối", **Then** app không kết nối lại.
4. **Given** sai mật khẩu hoặc máy tính đã tắt, **When** kết nối lại thất bại 5 lần, **Then** app về màn hình chính và báo lỗi.

---

### User Story 2 - Đồng bộ clipboard (Priority: P1)

Người dùng copy chữ trên máy tính và muốn dán vào điện thoại (ví dụ mã OTP, đường link), hoặc ngược lại.

**Why this priority**: Chrome Remote Desktop có sẵn; thiếu nó thì rất bất tiện khi làm việc thật.

**Independent Test**: Copy chữ trên máy tính → mở menu Clipboard trên điện thoại thấy đúng chữ đó; gõ chữ trên điện thoại → bấm Gửi → Ctrl+V trên máy tính ra đúng chữ.

**Acceptance Scenarios**:

1. **Given** đang kết nối, **When** máy tính có chữ mới trong clipboard, **Then** điện thoại nhận được trong ≤ 1 giây, hiện thông báo nhỏ "Đã nhận clipboard" và lưu trong bảng Clipboard (nút "Chép vào điện thoại").
2. **Given** bảng Clipboard mở, **When** người dùng dán/gõ chữ vào ô và bấm "Gửi sang máy tính", **Then** clipboard máy tính chứa đúng chữ đó (kể cả tiếng Việt).
3. **Given** clipboard máy tính là ảnh hoặc file, **Then** không gửi gì (chỉ hỗ trợ chữ).

---

### User Story 3 - Đổi chất lượng hình và chọn màn hình (Priority: P2)

Người dùng dùng 4G yếu muốn giảm chất lượng cho mượt; người dùng có 2 màn hình muốn chuyển sang màn hình phụ.

**Why this priority**: Hiện chỉ đổi được bằng cờ dòng lệnh trên máy tính, người dùng ở xa không làm được.

**Independent Test**: Đang xem, chọn "Tiết kiệm" → video vẫn chạy, thống kê cho thấy fps/bitrate giảm; chọn màn hình 2 → hình chuyển sang màn hình 2 và chuột điều khiển đúng màn hình đó.

**Acceptance Scenarios**:

1. **Given** đang xem, **When** chọn mức Tiết kiệm / Cân bằng / Cao / Tối đa, **Then** hình đổi trong ≤ 3 giây mà không phải kết nối lại.
2. **Given** máy tính có nhiều màn hình, **When** mở menu Màn hình, **Then** thấy danh sách màn hình (kèm độ phân giải) và chọn được màn hình khác; chuột/chạm áp dụng cho màn hình đang xem.
3. **Given** máy tính chỉ có 1 màn hình, **Then** menu chỉ hiện 1 lựa chọn.
4. **Given** kết nối lại sau khi rớt mạng, **Then** giữ lựa chọn chất lượng và màn hình trước đó.

---

### User Story 4 - Gửi file từ điện thoại sang máy tính (Priority: P2)

Người dùng muốn gửi ảnh/tài liệu trên điện thoại sang máy tính khi đang điều khiển.

**Why this priority**: Tính năng có trong Chrome Remote Desktop, thường dùng để chuyển ảnh/tài liệu.

**Independent Test**: Chọn một file 5 MB trên điện thoại → thanh tiến trình chạy → file xuất hiện trong `Downloads\RemoteDesktop` trên máy tính với nội dung giống hệt.

**Acceptance Scenarios**:

1. **Given** đang kết nối, **When** bấm "Gửi file" và chọn một hoặc nhiều file, **Then** thấy tiến trình (%) từng file và thông báo "Đã lưu vào ..." khi xong.
2. **Given** file trùng tên đã có, **Then** file mới được đổi tên (`ten (1).ext`), không ghi đè.
3. **Given** tên file chứa ký tự nguy hiểm (`..\`, `:`), **Then** máy tính làm sạch tên, file luôn nằm trong thư mục đích.
4. **Given** mất kết nối giữa chừng, **Then** máy tính xoá file dở dang.
5. **Given** đang gửi file, **Then** chuột/bàn phím vẫn phản hồi bình thường.

### Edge Cases

- Clipboard rất dài (> 1 MB): cắt bỏ, không gửi.
- File > 4 GB: từ chối với thông báo.
- Chọn màn hình không tồn tại: máy tính bỏ qua và giữ màn hình cũ.
- ffmpeg không khởi động được với cấu hình mới: quay lại cấu hình cũ và báo lỗi cho điện thoại.
- Phiên bản host cũ (không có kênh điều khiển mới): app vẫn xem/điều khiển được, chỉ ẩn các nút mới.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: App PHẢI tự kết nối lại tối đa 5 lần (cách nhau 1, 2, 3, 4, 5 giây) khi kết nối mất ngoài ý muốn, và cho phép huỷ.
- **FR-002**: Máy tính PHẢI gửi chữ mới trong clipboard sang điện thoại trong ≤ 1 giây khi đang có người xem.
- **FR-003**: Điện thoại PHẢI gửi được chữ (UTF‑8, ≤ 1 MB) vào clipboard máy tính.
- **FR-004**: Điện thoại PHẢI chọn được 4 mức chất lượng: Tiết kiệm (30 fps, 2.5 Mbps), Cân bằng (60 fps, 5 Mbps), Cao (60 fps, 10 Mbps), Tối đa (60 fps, 20 Mbps). Mặc định lấy theo cờ `-fps`/`-bitrate` của máy tính.
- **FR-005**: Điện thoại PHẢI xem danh sách và chọn màn hình; thao tác chuột PHẢI áp dụng cho màn hình đang xem.
- **FR-006**: Đổi chất lượng/màn hình PHẢI không làm đứt kết nối WebRTC.
- **FR-007**: Điện thoại PHẢI gửi được file (≤ 4 GB mỗi file) sang `Downloads\RemoteDesktop` của máy tính, có tiến trình và kết quả.
- **FR-008**: Máy tính PHẢI làm sạch tên file, không ghi đè, xoá file dở khi lỗi.
- **FR-009**: Truyền file và clipboard PHẢI dùng kênh riêng, không chặn kênh chuột/bàn phím.
- **FR-010**: App PHẢI tương thích với host cũ (thiếu kênh `control`/`file` thì ẩn tính năng mới).

### Key Entities

- **Control message**: tin nhắn JSON trên kênh `control` (info, clip, quality, monitor, error). Xem `contracts/datachannels.md`.
- **File transfer**: id, tên, kích thước, số byte đã nhận, trạng thái.
- **Quality preset**: tên, fps, bitrate.
- **Monitor**: số thứ tự, rộng, cao, có phải màn hình chính.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Sau khi rớt mạng ngắn, hình trở lại trong ≤ 15 giây mà người dùng không phải chạm gì.
- **SC-002**: Clipboard máy tính → điện thoại ≤ 1 giây.
- **SC-003**: Đổi chất lượng/màn hình: hình mới xuất hiện ≤ 3 giây, không cần kết nối lại.
- **SC-004**: File 100 MB qua Wi‑Fi gửi xong với tốc độ ≥ 3 MB/s; nội dung giống hệt (kiểm tra bằng kiểm thử tự động).
- **SC-005**: Các bài kiểm thử cũ và mới (`go test ./...`, gồm kiểm thử trình duyệt) đều qua.

## Assumptions

- Âm thanh từ máy tính không nằm trong bản này: ffmpeg trên Windows không có sẵn cách thu âm thanh hệ thống (WASAPI loopback) mà không cài driver; sẽ làm ở spec sau.
- Gửi file chiều máy tính → điện thoại không nằm trong bản này (cần duyệt thư mục máy tính; để spec sau).
- Clipboard chỉ hỗ trợ chữ; điện thoại không tự đọc clipboard (trình duyệt cần thao tác của người dùng), nên người dùng dán vào ô rồi bấm Gửi.
- Thứ tự màn hình theo cách hiện có: màn hình chính là số 0.
