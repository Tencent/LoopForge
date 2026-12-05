# Tài liệu tham khảo chuyên sâu về kiểm thử Laravel

> Tệp này là tài liệu tham khảo bổ sung về Laravel/PHPUnit cho `test-generation`, không được tính là một kỹ năng con độc lập và cũng không cung cấp điểm gọi tường minh bằng `@`. Tải theo nhu cầu khi khớp các tín hiệu như Laravel, PHPUnit, Pest, Feature Test, Factory, Queue fake, HTTP fake, Sanctum.

## Phân tầng kiểm thử

- Feature Test: Bao phủ HTTP, route, middleware, phân quyền, xác thực dữ liệu (validation) và tác dụng phụ trên cơ sở dữ liệu; là mức ưu tiên mặc định cho các tính năng nghiệp vụ Laravel.
- Unit Test: Bao phủ service thuần, Action, value object, lớp rule; không phụ thuộc HTTP và hạn chế tối đa chạm vào cơ sở dữ liệu.
- Integration Test: Bao phủ các hành vi xuyên ranh giới như hàng đợi (queue), adapter dịch vụ bên ngoài, bộ nhớ đệm (cache), hệ thống tệp.
- Regression Test: Mỗi lỗi đã được sửa phải bổ sung ít nhất một ca kiểm thử thất bại trước đó (fail-first) hoặc có thể tái hiện lại.

## Quy tắc cơ bản

1. Một bài test chỉ xác minh một hành vi chính, đặt tên bằng tiền tố `test_` hoặc mô tả `it ...` rõ ràng.
2. Đồng thời khẳng định (assert) cả phản hồi và tác dụng phụ: HTTP status, cấu trúc JSON, trạng thái cơ sở dữ liệu, việc hàng đợi/sự kiện/thông báo có được phát đi hay không.
3. Mọi dữ liệu kiểm thử ưu tiên dùng Factory, nghiêm cấm rải rác lệnh raw `DB::table()->insert()` trong các bài test nghiệp vụ.
4. Fake phải được thiết lập trước hành động: gọi `Queue::fake()` trước, sau đó mới thực thi yêu cầu, cuối cùng mới khẳng định.
5. HTTP bên ngoài, email, thông báo, hàng đợi, sự kiện, Storage mặc định phải fake, trừ khi bài test hiện tại xác minh rõ ràng tích hợp thực tế.
6. Khi liên quan đến quyền hạn, phải kiểm thử đồng thời cả luồng cho phép và luồng từ chối.

## Chiến lược cơ sở dữ liệu

- `RefreshDatabase`: Lựa chọn mặc định, đảm bảo migration nhất quán với cơ sở dữ liệu kiểm thử.
- `DatabaseTransactions`: Nhanh hơn, nhưng không thể xác minh migration; chỉ sử dụng khi dự án đã được điều chỉnh phù hợp rõ ràng.
- `DatabaseMigrations`: Chạy/rollback migration cho mỗi bài test, chi phí cao, chỉ dùng khi cần xác minh hành vi migration.
- Khẳng định cơ sở dữ liệu sử dụng `assertDatabaseHas()`, `assertDatabaseMissing()`; số tiền kiểu DECIMAL khẳng định theo chuỗi (string) để tránh sai số độ chính xác của float.

## Mẫu Feature Test

```php
public function test_user_can_update_own_profile(): void
{
    Queue::fake();

    $user = User::factory()->create();

    $response = $this
        ->actingAs($user)
        ->patchJson('/api/profile', [
            'name' => 'Ada Lovelace',
        ]);

    $response
        ->assertOk()
        ->assertJsonPath('success', true)
        ->assertJsonPath('data.name', 'Ada Lovelace');

    $this->assertDatabaseHas('users', [
        'id' => $user->id,
        'name' => 'Ada Lovelace',
    ]);

    Queue::assertNothingPushed();
}
```

## Kiểm thử xác thực dữ liệu và phân quyền

- Xác thực biểu mẫu (validation): khẳng định mã 422, lỗi trường dữ liệu, không phát sinh tác dụng phụ trên cơ sở dữ liệu.
- Từ chối phân quyền: khẳng định mã 403 hoặc error envelope thống nhất của dự án.
- Thiếu xác thực danh tính: khẳng định mã 401 và xác nhận không làm rò rỉ lỗi nội bộ.
- API Resource: khẳng định trường dữ liệu tồn tại, trường nhạy cảm không tồn tại, trường quan hệ chỉ xuất hiện khi dùng `whenLoaded()`.

## Mẫu Factory

- Mỗi model cốt lõi đều phải có Factory.
- Trạng thái sử dụng `state()`: như `active()`, `suspended()`, `verified()`.
- Quan hệ được tạo thông qua việc kết hợp các Factory, không viết tay hàng loạt dữ liệu phụ thuộc trong phần thân bài test.
- Các bài test cần tác dụng phụ có thể sử dụng `afterCreating()`, nhưng cần tránh che giấu quá nhiều điều kiện tiên quyết nghiệp vụ.
- Kịch bản hàng loạt sử dụng sequence để bao phủ các trạng thái và giá trị biên khác nhau.

## Fake và Mock

| Công cụ | Mục đích | Khẳng định |
| - | - | - |
| `Queue::fake()` | Tác vụ hàng đợi | `assertPushed()`, `assertNothingPushed()` |
| `Event::fake()` | Sự kiện miền (domain event) | `assertDispatched()` |
| `Notification::fake()` | Thông báo | `assertSentTo()` |
| `Mail::fake()` | Email | `assertSent()`, `assertQueued()` |
| `Storage::fake()` | Tải lên/ghi tệp | `assertExists()`, `assertMissing()` |
| `Http::fake()` | API bên ngoài | `assertSent()`, mô phỏng timeout/lỗi |
| `Bus::fake()` | chain/batch | `assertChained()`, `assertBatched()` |

Việc mock các lớp service chỉ dùng để cô lập ranh giới bên ngoài hoặc các phụ thuộc đắt đỏ; các quy tắc nghiệp vụ cốt lõi ưu tiên thực thi thật, tránh việc bài test chỉ xác minh các lời gọi mock.

## N+1 và hồi quy hiệu năng

- Ghi lại đường cơ sở (baseline) số lượng truy vấn cho các API danh sách; khi thêm mới trường quan hệ bắt buộc phải kiểm thử lại.
- Sau khi sử dụng `with()`, `withCount()`, `withExists()`, khẳng định các trường trong phản hồi và số lượng truy vấn.
- Khẳng định hiệu năng không thay thế khẳng định chức năng; nếu cần định lượng hiệu năng, phối hợp cùng `performance-benchmark`.

## Kiểm thử tác vụ dài và hàng đợi

- API Init-Step-Poll cần bao phủ: khởi tạo thành công, tính lũy đẳng khi khởi tạo lặp lại, một bước thành công, một bước thất bại, thăm dò (poll) hoàn tất, thăm dò thất bại.
- Job cần bao phủ: luồng thành công, thử lại khi có ngoại lệ, thực thi lặp lại có tính lũy đẳng, bù trừ trong `failed()`.
- Xử lý hàng loạt (batch) cần bao phủ: thay đổi trạng thái của `then`, `catch`, `finally`.

## Lệnh chạy

```bash
php artisan test
./vendor/bin/phpunit
./vendor/bin/phpunit --filter test_user_can_update_own_profile
./vendor/bin/phpstan analyse --level=8
```

## Bằng chứng bàn giao

Khi bàn giao các tác vụ liên quan đến kiểm thử Laravel, ít nhất phải cung cấp:

- Đường dẫn các tệp kiểm thử được thêm mới/chỉnh sửa.
- Lệnh đã chạy.
- Kết quả đạt/thất bại.
- Nếu thất bại, nêu rõ nguyên nhân gây tắc nghẽn và đầu vào cần thiết cho bước tiếp theo.
