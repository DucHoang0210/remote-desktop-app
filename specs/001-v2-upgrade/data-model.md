# Data Model: Nâng cấp v2

## Quality preset (phía điện thoại)
| Tên | id | fps | kbps |
|---|---|---|---|
| Tiết kiệm | `low` | 30 | 2500 |
| Cân bằng | `balanced` | 60 | 5000 |
| Cao | `high` | 60 | 10000 |
| Tối đa | `max` | 60 | 20000 |
Máy tính giới hạn fps 5..120, kbps 300..50000.

## Monitor
`{ i: số thứ tự (0 = chính), w, h, primary }`

## File transfer (phía máy tính)
| Trường | Ý nghĩa |
|---|---|
| id | do điện thoại tạo |
| name | tên đã làm sạch |
| size | số byte khai báo (≤ 4 GiB) |
| received | số byte đã ghi |
| part | đường dẫn file tạm `*.part` |
Trạng thái: `receiving` → `done` (đổi tên, trả `ok`) hoặc `failed` (xoá `.part`, trả `error`).

## Capture state (theo từng phiên)
`{ fps, kbps, monitor }`, bắt đầu bằng giá trị cờ dòng lệnh; đổi qua kênh control.
