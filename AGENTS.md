# Quy ước Git của ape-control-plane

Áp dụng các quy ước sau cho mọi task trong repo này.

## Đặt tên branch

Dùng `<type>/<ticket-id>-<short-description>` nếu task có mã Jira, Redmine hoặc GitLab Issue. Nếu task không có mã ticket, dùng `<type>/<short-description>`. Viết mô tả ngắn, đúng nội dung xử lý, dùng dấu `-` giữa các từ và tránh khoảng trắng hoặc tiếng Việt có dấu.

| Type | Mục đích |
| --- | --- |
| `feature` | Phát triển tính năng mới |
| `bugfix` | Sửa lỗi thông thường |
| `hotfix` | Sửa lỗi khẩn cấp trên production |
| `refactor` | Tái cấu trúc code mà không thay đổi nghiệp vụ |
| `chore` | Cấu hình, dependency, Docker hoặc tooling |
| `docs` | Cập nhật tài liệu |
| `test` | Thêm hoặc sửa test |
| `release` | Chuẩn bị phiên bản phát hành |

Trước khi tạo branch mới, checkout branch gốc của task và pull bản mới nhất từ remote. Ví dụ khi branch gốc là `develop`:

```sh
git checkout develop
git pull origin develop
git checkout -b feature/BGP-101-add-peer-api
```

Các tên branch hợp lệ khác gồm `bugfix/BGP-102-fix-grpc-reconnect`, `refactor/BGP-103-split-peer-service` và `chore/BGP-104-update-dockerfile`.

## Viết commit message

Dùng `<type>(<scope>): <description>`. Chọn `scope` theo chức năng hoặc module bị ảnh hưởng. Nếu không cần scope, dùng `<type>: <description>`.

| Type | Mục đích |
| --- | --- |
| `feat` | Thêm tính năng mới |
| `fix` | Sửa lỗi |
| `docs` | Cập nhật tài liệu |
| `refactor` | Tái cấu trúc code |
| `test` | Thêm hoặc sửa test |
| `style` | Định dạng code mà không thay đổi logic |
| `chore` | Cấu hình, dependency hoặc công việc kỹ thuật khác |
| `perf` | Tối ưu hiệu năng |
| `build` | Thay đổi quá trình build hoặc Docker |
| `ci` | Thay đổi pipeline CI/CD |
| `revert` | Hoàn tác commit |

Ví dụ commit message:

```text
feat(peer): add API to create BGP neighbor
fix(grpc): handle reconnect when GoBGP is unavailable
refactor(route): separate EVPN route processing logic
chore(docker): optimize Docker image build
docs(readme): update local setup instructions
```

- Viết mô tả ngắn gọn, rõ ràng và đúng với thay đổi. Tránh các nội dung chung chung như `update`, `fix bug`, `change code`, `done` hoặc `test`.
- Mỗi commit chỉ nên tập trung vào một nhóm thay đổi liên quan.
- Không commit code chưa hoàn chỉnh, file build, thông tin nhạy cảm hoặc cấu hình cá nhân.
- Trước khi push, kiểm tra lại code và xác nhận project build thành công.
