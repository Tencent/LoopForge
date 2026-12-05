# Phát triển chuyên sâu Laravel

> Tệp này là tài liệu tham khảo bổ sung chuyên biệt cho framework Laravel/PHP của `dev-expert`, không tính là một sub-skill độc lập và cũng không cung cấp điểm vào gọi tường minh qua `@`. Khi bắt gặp các tín hiệu như Laravel, Eloquent, Blade, artisan, Migration, Form Request, Queue, PHPUnit, PHPStan, hãy tải phối hợp theo nhu cầu cùng `code-generation`, `cms-development`, `mysql-database`, `api-design`, `software-project`.

## Phạm vi áp dụng

- Áp dụng: phát triển ứng dụng Laravel, truy vấn Eloquent, Blade, API Resource, Form Request, Queue/Job, Migration, PHPUnit/Pest, PHPStan, cấu hình cache triển khai và hiệu năng.
- Không áp dụng: phát triển PHP core, cải tạo nhân CMS không phải Laravel, sinh mã chuyên dụng Laravel khi chưa xác nhận loại framework.
- Phiên bản PHP: lấy `composer.json` của dự án, CI và môi trường production làm chuẩn. Dự án Laravel mới có thể ưu tiên PHP 8.2+; trước khi dùng các tính năng PHP 8.4 bắt buộc phải xác nhận môi trường chạy có hỗ trợ.

## Quy tắc kiến trúc

1. Giữ Controller mỏng: chỉ làm xác thực và phân quyền, kiểm tra hợp lệ request, gọi Service/Action, trả về Response.
2. Điều phối nghiệp vụ ưu tiên đặt ở Service hoặc invokable Action đơn mục đích; Model chỉ đảm nhận quan hệ, scope, accessor, mutator và các hành vi gắn kết trong domain.
3. Dùng Form Request ở ranh giới HTTP; đầu vào phức tạp chuyển qua `toDto()` thành đối tượng tham số có kiểu dữ liệu rõ ràng.
4. Đầu ra API dùng Resource hoặc Resource Collection, nghiêm cấm Controller trả trực tiếp raw model / `toArray()` làm contract dài hạn.
5. Tác dụng phụ (side effects) dùng Event/Listener hoặc Job đảm nhận, tránh gửi thông báo, ghi cache, gọi bên thứ ba trực tiếp trong Controller.
6. Lớp trừu tượng mới phải có điểm tái sử dụng thực tế; khi có ít hơn 3 điểm gọi hãy ưu tiên viết nội tuyến (inline), tránh phân tầng quá mức.

## Thiết kế Laravel API

- Ưu tiên contract: định nghĩa contract đầu vào bằng Form Request và contract đầu ra bằng API Resource trước, rồi mới viết Controller.
- Chuẩn hóa envelope cho phản hồi lỗi, ví dụ `{ "success": false, "error": { "code": "...", "message": "..." } }`.
- Ưu tiên thêm trường mới hơn là sửa/xóa trường; khi xóa trường bắt buộc phải đánh dấu deprecated trước và cấp khoảng thời gian chuyển đổi.
- Phản hồi từ API bên thứ ba luôn được coi là dữ liệu không đáng tin cậy, trước khi đi vào logic nghiệp vụ phải dùng DTO hoặc lớp kiểm tra chuyên biệt để ràng buộc cấu trúc.
- Tài nguyên đa tenant/cha-con sử dụng scoped route model binding để tránh vượt quyền xuyên tenant.

## Quy tắc Eloquent và truy vấn

- Bật `Model::preventLazyLoading(!app()->isProduction())` ở môi trường phát triển để bắt lỗi N+1.
- Chỉ chọn các cột cần thiết: `select(['id', 'title', 'user_id'])`, khi tải quan hệ cũng chỉ định rõ cột.
- Đếm bằng `withCount()` / `withExists()`, cấm tải toàn bộ quan hệ rồi mới count.
- Cập nhật hàng loạt ưu tiên thao tác ở cấp cơ sở dữ liệu; nhưng khi liên quan đến observer, audit, sự kiện, dọn dẹp tệp thì bắt buộc phải `save()` từng model hoặc nêu rõ lý do bỏ qua.
- Xử lý dữ liệu lớn dùng `chunkById()` / lazy collection, đồng thời làm rõ rủi ro ghi đồng thời.
- Chèn/cập nhật hàng loạt ưu tiên `upsert()`, đồng thời nêu rõ khóa duy nhất và các cột cập nhật.
- Cấm dùng `$guarded = []` trong model, bắt buộc phải khai báo `$fillable` tường minh hoặc dùng DTO được kiểm soát.

## Các bẫy phổ biến trên production

| Tình huống | Rủi ro | Cách xử lý |
| - | - | - |
| `Model::where()->update()` | Bỏ qua Eloquent observer, audit, model events | Dùng `lockForUpdate() + save()` khi cần kích hoạt sự kiện; nếu thực sự bỏ qua để chạy hàng loạt thì ghi rõ lý do |
| `attach/detach/sync/updateExistingPivot` | Ghi trực tiếp bảng pivot, không kích hoạt pivot model events | Khi cần audit hãy tạo pivot thành model thực sự và ghi thông qua model |
| Observer xóa tệp | Dọn dẹp đường dẫn cấp cha có thể xóa nhầm tệp của bản ghi cùng cấp | Giới hạn thao tác xóa trong đường dẫn của bản ghi hiện tại, việc dọn dẹp phức tạp giao cho Action |
| `chunkById + json_decode + update` | Ghi đồng thời trường JSON bị ghi đè bởi snapshot cũ | Sửa đổi nông dùng biểu thức nguyên tử của DB; sửa đổi phức tạp cần khóa hoặc cửa sổ bảo trì |
| `DB::afterCommit()` | Chỉ tránh thực thi khi rollback, không chịu trách nhiệm thử lại khi thất bại sau commit | Tác dụng phụ bên ngoài mặc định chuyển sang queued job + retry + xử lý failed |
| JsonResource trả trực tiếp Carbon | Có thể bỏ qua định dạng ngày của model cast | Định dạng ngày API bằng format tường minh bên trong Resource và viết test |
| Mảng lồng nhau chỉ viết `items.*.field` | Phần tử vô hướng có thể vượt qua rule cục bộ gây lỗi runtime | Thêm đồng thời `items.* => array` |

## Migration và thay đổi dữ liệu

- Cấm sửa ngược các migration đã thực thi trên môi trường dùng chung; tạo migration mới để xử lý các thay đổi tiếp theo.
- Tách riêng DDL và backfill dữ liệu; thay đổi bảng lớn ưu tiên mô hình expand-contract: thêm cột mới -> backfill -> chuyển đọc/ghi -> xóa cột cũ.
- Khóa ngoại dùng `foreignId()->constrained()`, các cột lọc thường xuyên phải thêm chỉ mục và nêu rõ đường dẫn truy vấn.
- Các migration PostgreSQL cần commit/giải phóng khóa thực sự theo từng dòng nên đặt `$withinTransaction = false`; phần lớn DDL của MySQL sẽ tự động commit ngầm, vẫn cần viết phương án rollback.
- Backfill dữ liệu phải có tính tái nhập (idempotent), tránh chèn trùng hoặc ghi đè nhầm khi chạy `migrate:fresh` hoặc chạy lại.

## Queue và tác vụ bất đồng bộ

- Job bắt buộc phải cài đặt luồng xử lý thất bại: `failed(Throwable $exception)`, số lần thử lại, chiến lược backoff, khóa lũy đẳng (idempotency key).
- Phụ thuộc tuần tự dùng `Bus::chain()`, xử lý theo lô dùng `Bus::batch()`.
- Thêm giới hạn tốc độ và timeout cho các lời gọi API bên ngoài; yêu cầu trùng lặp dùng khóa duy nhất hoặc `ShouldBeUnique`.
- Thay đổi trạng thái + tác dụng phụ bên ngoài ưu tiên điều phối job sau transaction, và có cơ chế bù trừ cho trạng thái thất bại.
- **Kết nối với Init-Step-Poll**: Các tác vụ dài cần hiển thị tiến độ ra frontend / cho phép hủy (nhập xuất hàng loạt / tạo trang tĩnh / thu thập và đồng bộ), dùng `Init → Step → Poll` bọc lấy Queue Job — Init điều phối Job và tạo bản ghi tác vụ, Step (hoặc xử lý theo lô bên trong Job) cập nhật tiến độ, Poll truy vấn trạng thái tác vụ; tác vụ bất đồng bộ thuần backend có thể dùng trực tiếp Queue trần, không cần bọc Init-Step-Poll.

## Sẵn sàng cho production

- Kiểm tra các cấu hình trọng yếu khi khởi động: API key, DSN, queue, cache, storage, fail fast khi bị thiếu.
- Cung cấp `/health` và `/ready`: điểm cuối trước kiểm tra tiến trình có phản hồi, điểm cuối sau kiểm tra DB/Redis/các phụ thuộc trọng yếu.
- Trước khi triển khai thực thi `config:cache`, `route:cache`, `view:cache`, và xác nhận cấu hình động không phụ thuộc vào việc thay đổi `.env` lúc runtime.
- OPcache, preload, JIT chỉ bật sau khi đã xác nhận phiên bản PHP, độ tương thích framework và phương án rollback.

## Lệnh xác minh

Lựa chọn theo công cụ thực tế của dự án, giữ lại ít nhất một bằng chứng có thể tái lập:

```bash
composer validate
composer test
./vendor/bin/phpunit
./vendor/bin/phpstan analyse --level=8
php artisan test
php artisan route:list
```

## Reference liên quan

- `code-generation`: triển khai Controller, Service, Action, Job, Resource.
- `api-design`: contract giao diện API, envelope lỗi, chiến lược phiên bản, tác vụ dài Init-Step-Poll.
- `mysql-database`: chỉ mục, transaction, truy vấn chậm, rollback migration.
- `test-generation` + `laravel-testing`: Feature Test, Factory, Fake/Mock.
- `software-project`: phát hành, rollback, giám sát, cảnh báo, kiểm tra định kỳ.
