# Tham khảo chuyên đề kiểm thử Java (java-testing)

> Tệp này là tài liệu tham khảo bổ sung về Java/JUnit cho `test-generation`, **không được tính là một kỹ năng con độc lập và cũng không cung cấp điểm gọi tường minh bằng `@`**. Tải theo nhu cầu khi khớp các tín hiệu như Java, JUnit 5, Mockito, Spring Boot Test, MockMvc, kiểm thử lát cắt (slice test), Testcontainers, và phối hợp cùng `java-development.md`, `api-design.md`.

## Phân tầng kiểm thử

- **Kiểm thử đơn vị (JUnit 5 + Mockito)**: Bao phủ logic nghiệp vụ thuần túy, điều kiện biên, nhánh ngoại lệ; **không khởi động Spring container**, đối tượng cần kiểm thử được `new` trực tiếp, các phụ thuộc dùng đối tượng thay thế (test double) truyền qua constructor injection.
- **Kiểm thử lát cắt (`@WebMvcTest` / `@DataJpaTest` / `@JsonTest`)**: Chỉ nạp tầng mục tiêu và cấu hình cần thiết, nhanh hơn một bậc so với toàn bộ context; là **mức ưu tiên mặc định** để xác minh tầng Web và tầng lưu trữ bền vững (persistence).
- **Kiểm thử tích hợp (`@SpringBootTest`)**: Bao phủ luồng xuyên tầng, transaction, đối tượng thay thế cho phụ thuộc ngoài thực tế (Testcontainers); chỉ sử dụng khi kiểm thử lát cắt không thể bao phủ.
- **Kiểm thử hồi quy**: Mỗi lỗi đã sửa cần bổ sung ít nhất một ca kiểm thử có thể tái hiện (cho chạy lỗi trước hoặc nêu rõ các bước tái hiện).

## Quy tắc cơ bản

1. Một ca kiểm thử chỉ xác minh một hành vi chính; đặt tên theo mẫu `tênPhươngThức_ngữCảnh_kỳVọng` (ví dụ `transfer_insufficientBalance_throws`), không dùng `test1`.
2. Khẳng định (assert) đồng thời **giá trị trả về và tác dụng phụ**: trạng thái phản hồi/JSON, trạng thái cơ sở dữ liệu, phát sự kiện, gửi MQ, ghi bộ nhớ đệm (cache).
3. Dùng AssertJ (`assertThat`) hoặc các hàm khẳng định gốc của JUnit 5; **nghiêm cấm việc chỉ khẳng định "không ném ngoại lệ"** rồi coi là đạt.
4. Thời gian, giá trị ngẫu nhiên, múi giờ, sinh ID phải có thể tiêm vào (`Clock`, `IdGenerator`); nghiêm cấm gọi trực tiếp `System.currentTimeMillis()`, `LocalDate.now()` trong kiểm thử.
5. Kiểm thử phải có thể thực thi lặp lại: không phụ thuộc thứ tự chạy, không dùng chung trạng thái tĩnh có thể thay đổi; đặt lại trạng thái bằng `@BeforeEach`.
6. Khi liên quan đến phân quyền và xác thực đầu vào, **phải bao phủ theo cặp cả luồng cho phép lẫn luồng từ chối**, không được chỉ kiểm thử happy path.
7. Tập trung khởi tạo dữ liệu kiểm thử tại `@TestConfiguration` / Builder / Fixture, không rải rác các chuỗi setter dài trong thân hàm kiểm thử.

## Chiến lược Spring Container

- **Mặc định không khởi động container**: Kiểm thử đơn vị ưu tiên Mockito thuần; chỉ khi cần năng lực của container mới nâng lên kiểm thử lát cắt hoặc tích hợp.
- Khi cần container thì **làm kiểm thử lát cắt trước, tích hợp sau**, tránh dùng `@SpringBootTest` cho mọi kiểm thử (chi phí khởi động context sẽ kéo chậm toàn bộ bộ kiểm thử).
- Lựa chọn `webEnvironment` của `@SpringBootTest` theo nhu cầu: `MOCK` (mặc định, không chiếm cổng) / `RANDOM_PORT` (khi cần ngăn xếp HTTP thực tế).
- **Bộ nhớ đệm context**: Thận trọng khi dùng `@DirtiesContext` (việc hủy cache sẽ khiến các kiểm thử sau phải khởi động lại context); cố gắng khai báo tập trung `@MockBean` / `@TestConfiguration` để giảm phân mảnh cache.
- Đặt cấu hình kiểm thử trong `src/test/resources/application-test.yml` (`@ActiveProfiles("test")`), không làm ô nhiễm cấu hình chính; cô lập `Bean` dành riêng cho kiểm thử bằng `@Primary` hoặc `@Profile("test")`.

## Dữ liệu và phụ thuộc bên ngoài

| Loại phụ thuộc | Chiến lược khuyến nghị | Giải thích |
| - | - | - |
| Cơ sở dữ liệu quan hệ | `@DataJpaTest` + H2 (nhanh) hoặc **Testcontainers** (ưu tiên tính nhất quán hành vi) | Cú pháp, hàm và hành vi khóa đặc thù của MySQL/PostgreSQL bắt buộc phải xác minh bằng Testcontainers |
| Transaction | Gắn `@Transactional` lên phương thức kiểm thử để tự động rollback | ⚠️ Điều này khiến các ràng buộc trì hoãn, tác dụng phụ bất đồng bộ, `afterCommit` **không có hiệu lực**; khi cần commit thực sự hãy dùng `@Commit` hoặc Testcontainers |
| Bộ nhớ đệm / Redis | Testcontainers hoặc đối tượng thay thế `@MockBean` | Khẳng định cả "hit/miss" và hành vi hết hạn, không chỉ khẳng định giá trị trả về |
| Hàng đợi thông điệp (MQ) | Testcontainers hoặc mock producer được tiêm vào | Khẳng định nội dung thông điệp, số lần gửi, số lần thử lại |
| HTTP bên ngoài | WireMock / MockWebServer | Bắt buộc mô phỏng tường minh **quá thời gian (timeout)** và **5xx**, xác minh nhánh hạ cấp (fallback) |
| Thời gian | Tiêm `Clock`, `Clock.fixed(...)` | Cố định thời điểm "hiện tại" rồi khẳng định logic hết hạn/quá thời gian |
| Hệ thống tệp | `@TempDir` của JUnit 5 | Không ghi vào thư mục nghiệp vụ thực tế |

- Cô lập dữ liệu kiểm thử: cơ sở dữ liệu dùng rollback hoặc schema độc lập cho mỗi lớp; **nghiêm cấm phụ thuộc vào dữ liệu còn sót lại từ các kiểm thử khác**.

## Mẫu kiểm thử tầng Web

```java
@WebMvcTest(OrderController.class)
class OrderControllerTest {

    @Autowired MockMvc mockMvc;
    @MockBean OrderService orderService;   // 只替身依赖，不启动真实服务

    @Test
    void create_validRequest_returns201() throws Exception {
        when(orderService.create(any())).thenReturn(new OrderVO(1L, "PAID"));

        mockMvc.perform(post("/api/orders")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"sku\":\"A1\",\"qty\":2}"))
                .andExpect(status().isCreated())
                .andExpect(jsonPath("$.data.id").value(1))
                .andExpect(jsonPath("$.data.internalCost").doesNotExist());  // 敏感字段不外泄

        verify(orderService).create(any());    // 断言副作用：确实调用了服务
    }
}
```

- Dự án dùng response envelope thống nhất thì khẳng định theo quy ước của `api-design` (như `$.code`, `$.message`, `$.data`).
- Với tập kết quả lớn, khẳng định các trường phân trang (`total`, `page`, `hasNext`) chứ không chỉ khẳng định độ dài mảng.

## Kiểm thử xác thực đầu vào và phân quyền

- **Xác thực tham số**: Khẳng định mã 400 (hoặc mã lỗi xác thực thống nhất của dự án) + đường dẫn trường bị lỗi, đồng thời xác nhận **không có tác dụng phụ lên cơ sở dữ liệu**.
- **Từ chối phân quyền**: Khẳng định mã 403, và phản hồi không làm lộ chi tiết cài đặt nội bộ (tên lớp ngoại lệ, SQL, stack trace).
- **Thiếu xác thực/hết hạn**: Khẳng định mã 401; bao phủ riêng biệt cả trường hợp token hết hạn và chữ ký không hợp lệ.
- **Truy cập trái phép vượt quyền (IDOR)**: Dùng danh tính người dùng A truy cập tài nguyên của người dùng B, khẳng định 403 hoặc 404 (thống nhất theo quy chuẩn của dự án), **bắt buộc phải có ca kiểm thử này**.
- **Hợp đồng phản hồi**: Khẳng định các trường nhạy cảm như `password`, `idCard`, `internalId` **không tồn tại** (`jsonPath("$.password").doesNotExist()`).
- Ma trận phân quyền: Các tổ hợp trọng yếu giữa vai trò × API phải được bao phủ theo cặp cho phép/từ chối, không chỉ kiểm thử quyền cao nhất.

## Mock và đối tượng thay thế

| Ngữ cảnh | Công cụ | Cách khẳng định |
| - | - | - |
| Hành vi interface phụ thuộc | Mockito `when / thenReturn / thenThrow` | `verify(...)`, `ArgumentCaptor` bắt tham số đầu vào |
| Phương thức tĩnh / constructor | Mockito `mockStatic` / `mockConstruction` (**thận trọng khi dùng**, ưu tiên tái cấu trúc thành phụ thuộc có thể tiêm vào) | `verify` |
| Dịch vụ HTTP bên ngoài | WireMock / MockWebServer | Khớp yêu cầu + stub phản hồi (gồm timeout, 5xx) |
| Hành vi thực tế của cơ sở dữ liệu | Testcontainers | Khẳng định trên SQL và ràng buộc thực tế |
| Hàng đợi thông điệp | Testcontainers / mock producer | Nội dung thông điệp và số lần gửi |
| Thời gian | Tiêm `Clock` | Khẳng định hành vi dưới mốc thời gian cố định |

- Mock chỉ dùng để cô lập **ranh giới bên ngoài hoặc các phụ thuộc đắt đỏ**; các quy tắc nghiệp vụ cốt lõi phải được thực thi thật.
- **Nghiêm cấm kiểm thử rỗng**: Các kiểm thử chỉ xác minh "mock đã được gọi" mà không xác minh kết quả nghiệp vụ đều bị coi là không hợp lệ.
- `@MockBean` sẽ làm phân mảnh bộ nhớ đệm context của Spring; trường hợp nào dùng được constructor injection với Mockito thuần thì ưu tiên dùng Mockito thuần.

## N+1 và hồi quy hiệu năng

- Ghi nhận đường cơ sở số lượng câu lệnh SQL cho truy vấn danh sách JPA (`hibernate.generate_statistics` hoặc `datasource-proxy`); bắt buộc kiểm thử lại khi thêm trường liên kết.
- Khẳng định "trường liên kết có tồn tại" **+** "số lượng truy vấn không vượt đường cơ sở", ràng buộc kép để phòng ngừa hồi quy N+1.
- Khi ghi theo lô (batch), khẳng định số lượng batch và ranh giới transaction, không chỉ nhìn vào số dòng cuối cùng.
- Khẳng định hiệu năng **không thay thế khẳng định chức năng**; khi cần đối chiếu định lượng thì phối hợp với `performance-benchmark` (JMH).

## Kiểm thử đồng thời và bất đồng bộ

- `@Async` / thread pool: Dùng `Awaitility` hoặc `CountDownLatch` để chờ, **nghiêm cấm dùng `Thread.sleep` để đoán thời gian**.
- Hành vi quá thời gian: Dùng `assertTimeoutPreemptively` để xác minh timeout thực tế và việc giải phóng tài nguyên sau khi ngắt.
- Tranh chấp đồng thời: Dùng `ExecutorService` khởi tạo N luồng cùng đánh vào một tài nguyên, khẳng định "chỉ thành công một lần" (khóa lũy đẳng / khóa lạc quan / khóa phân tán).
- Tiêu thụ thông điệp: Dùng Testcontainers hoặc tiêm `Executor` đồng bộ, khẳng định kết quả xử lý, số lần thử lại và đích đến của dead-letter.
- Tác vụ định kỳ: Kích hoạt thủ công (bằng đối tượng thay thế `TaskScheduler`) rồi khẳng định tác dụng phụ, không phụ thuộc vào việc chờ đồng hồ thực tế.

## Lệnh chạy

```bash
# Maven：单测（Surefire，*Test）与集成测试（Failsafe，*IT）分离
mvn test
mvn test -Dtest=OrderControllerTest
mvn verify                                  # 含集成测试与质量门禁

# Gradle
./gradlew test
./gradlew test --tests '*OrderControllerTest'
./gradlew build
```

- Dùng báo cáo JaCoCo để đối chiếu độ phủ của **mã mới thêm**; **nghiêm cấm viết kiểm thử không có khẳng định chỉ để đủ chỉ tiêu độ phủ**.
- Các ca kiểm thử thất bại ở lần chạy đầu tiên bắt buộc phải nêu nguyên nhân tắc nghẽn (môi trường / phụ thuộc / dữ liệu), không được âm thầm bỏ qua (`@Disabled` phải ghi rõ lý do và điều kiện khôi phục).

## Bằng chứng bàn giao

Khi bàn giao các tác vụ liên quan đến kiểm thử Java, tối thiểu phải cung cấp:

- Đường dẫn tệp kiểm thử được thêm mới/chỉnh sửa.
- Lệnh thực thi (bao gồm lệnh lọc một lớp đơn lẻ `-Dtest=` / `--tests`).
- Kết quả đạt/thất bại (`Tests run: X, Failures: 0, Errors: 0, Skipped: 0`).
- Nếu thất bại: nguyên nhân tắc nghẽn và đầu vào cần thiết cho bước tiếp theo (như phụ thuộc bị thiếu, biến môi trường, dữ liệu kiểm thử).
