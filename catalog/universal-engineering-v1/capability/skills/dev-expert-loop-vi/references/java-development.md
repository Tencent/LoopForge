# Phát triển chuyên sâu Java (java-development)

> Tệp này là tài liệu tham khảo bổ sung chuyên sâu về Java/Spring của `dev-expert`, không được tính là một kỹ năng con độc lập và cũng không cung cấp điểm vào gọi tường minh bằng `@`. Khi khớp các tín hiệu như Java, Spring Boot, Spring, MyBatis, Hibernate, JPA, Maven, Gradle, JUnit, Mockito, JVM, GC, thread pool, đồng thời (concurrency) hoặc phân tích mã nguồn Java, hãy nạp phối hợp theo nhu cầu cùng với `code-generation`, `code-review`, `test-generation`, `performance-benchmark`, `software-project`.

## Phạm vi áp dụng

- Phù hợp: Đọc hiểu mã nguồn dự án Java, phát triển ứng dụng Spring Boot, thiết kế giao diện API, truy cập dữ liệu, kiểm thử đơn vị, phân tích đồng thời (concurrency), chẩn đoán cơ bản JVM/GC.
- Không phù hợp: Ép buộc áp dụng cấu trúc Spring khi chưa xác nhận ngôn ngữ/framework; không sử dụng tài liệu tham khảo này cho các dự án Android, thuần frontend, PHP/CMS.
- Phiên bản Java: Lấy `pom.xml`, `build.gradle` của dự án, CI và JDK trên môi trường production làm chuẩn. Chỉ được sử dụng các tính năng của Java 17/21 sau khi đã xác nhận phiên bản thực thi có hỗ trợ.

## Quy trình phân tích mã nguồn

1. **Đọc cấu trúc trước**: Kiểm tra thư mục, tên package, module, tệp build để nhận diện các tầng như Controller/Service/Repository/Domain.
2. **Tìm điểm vào**: Định vị lớp `main`, Controller, Message Listener, Scheduled Task, CommandLineRunner hoặc điểm vào nghiệp vụ cốt lõi.
3. **Đi sâu từng tầng**: Lần theo chuỗi lời gọi Controller -> Service -> Repository/Mapper -> thành phần phụ thuộc bên ngoài, đánh dấu các nhánh quan trọng và luồng ngoại lệ.
4. **Nhận diện phụ thuộc**: Rà soát phụ thuộc giữa các lớp, hiện thực interface, phụ thuộc vòng (circular dependency), tiêm cấu hình và các thành phần bên thứ ba.
5. **Tổng kết đầu ra**: Đưa ra tổng quan dự án, luồng cốt lõi, trách nhiệm của các lớp trọng yếu, các điểm rủi ro và đề xuất kiểm chứng.

### Mẫu đầu ra phân tích mã nguồn

```markdown
## 项目概览
- 技术栈：
- 分层架构：
- 构建工具：

## 核心流程
1. 入口：
2. 业务逻辑：
3. 数据访问：
4. 外部依赖：

## 关键类说明
| 类名 | 职责 | 关键方法 |
| --- | --- | --- |
| ... | ... | ... |

## 质量与风险
- 正确性：
- 性能：
- 安全：
- 并发：
- 建议验证：
```

## Cấu trúc chuẩn Spring Boot

```text
src/main/java/com/example/
├── config/          # 配置类
├── controller/      # REST API 层
├── service/         # 业务逻辑层
│   └── impl/
├── repository/      # JPA Repository 或 DAO
├── mapper/          # MyBatis Mapper
├── domain/entity/   # 实体类
├── dto/             # 请求/响应 DTO
├── exception/       # 自定义异常与统一异常处理
└── util/            # 无状态工具类
```

### Tra cứu nhanh các annotation thường gặp

| Ngữ cảnh | Annotation |
| - | - |
| REST Controller | `@RestController`, `@RequestMapping`, `@GetMapping`, `@PostMapping` |
| Tầng dịch vụ (Service) | `@Service`, `@Transactional` |
| Tầng lưu trữ (Repository) | `@Repository`, `@Mapper` |
| Tiêm phụ thuộc (DI) | Tiêm qua constructor, `@RequiredArgsConstructor` |
| Cấu hình | `@Configuration`, `@Bean`, `@ConfigurationProperties` |
| Kiểm tra hợp lệ tham số | `@Valid`, `@Validated`, `@NotNull`, `@NotBlank`, `@Size` |
| Bộ nhớ đệm (Cache) | `@Cacheable`, `@CacheEvict`, `@CachePut` |
| Xử lý ngoại lệ | `@RestControllerAdvice`, `@ExceptionHandler` |

## Quy chuẩn mã hóa

- Tên lớp dùng PascalCase, tên phương thức/biến dùng camelCase, hằng số dùng UPPER_SNAKE_CASE.
- Ưu tiên tiêm qua constructor (constructor injection), tránh tiêm trực tiếp vào trường (field injection); cố gắng khai báo các phụ thuộc dưới dạng kiểu interface.
- Không nuốt ngoại lệ; sau khi bắt ngoại lệ phải ghi log ngữ cảnh, chuyển đổi thành ngoại lệ nghiệp vụ hoặc tiếp tục ném ra.
- Sử dụng log SLF4J, cấm đưa `System.out.println()` vào mã nghiệp vụ.
- Controller không viết chi tiết nghiệp vụ, Service không tự ghép trực tiếp phản hồi HTTP, Repository/Mapper không gánh quy tắc nghiệp vụ.
- Đặt `@Transactional` tại ranh giới nghiệp vụ; lưu ý vấn đề tự gọi nội bộ (self-invocation), kiểu ngoại lệ và cấu hình transaction chỉ đọc.
- Tách biệt DTO và Entity, cấm phơi bày trực tiếp JPA Entity làm hợp đồng phản hồi API dài hạn.
- Ưu tiên dùng enum hoặc hằng số để biểu đạt magic number, mã trạng thái và loại nghiệp vụ.

## Truy cập dữ liệu

- JPA: Chú ý lazy loading, N+1, ranh giới transaction, xóa dây chuyền (cascade delete), dirty checking và truy vấn phân trang.
- MyBatis: Chú ý gán tham số SQL trong XML/annotation, cấm dùng `${}` để nối chuỗi đầu vào bên ngoài, ưu tiên `#{}`.
- Ghi hàng loạt: Sử dụng xử lý theo lô hoặc commit chia lô, xác định rõ kích thước transaction và chiến lược rollback khi thất bại.
- Hiệu năng truy vấn: Cung cấp căn cứ đánh index cho các trường xuất hiện tần suất cao trong WHERE/JOIN/ORDER BY, khi cần thiết thì phối hợp với `mysql-database`.

## Đồng thời và bất đồng bộ

- Thread pool bắt buộc phải cấu hình tường minh số thread lõi, số thread tối đa, độ dài hàng đợi, chính sách từ chối và tên thread.
- `CompletableFuture` cần chỉ định Executor, tránh làm đầy ForkJoinPool mặc định bởi các tác vụ bị block.
- Trạng thái dùng chung bắt buộc phải nêu rõ chiến lược an toàn luồng: đối tượng bất biến, biến cục bộ, khóa (lock), collection đồng thời hoặc lớp nguyên tử (atomic class).
- Ngữ cảnh phân tán cần chú ý tính lũy đẳng (idempotency), thử lại (retry), timeout, ngắt mạch (circuit breaking), hạ cấp dịch vụ (graceful degradation) và truy vết phân tán (distributed tracing).
- `@Async`, tác vụ định kỳ (scheduled task) và tiêu thụ thông điệp (message consumer) bắt buộc phải có xử lý ngoại lệ và log giám sát.

## Kiểm thử

- Kiểm thử đơn vị: JUnit 5 + Mockito, cô lập thuần logic nghiệp vụ, điều kiện biên và nhánh ngoại lệ.
- Kiểm thử tích hợp Spring: Chọn `@SpringBootTest`, `@WebMvcTest`, `@DataJpaTest` theo đúng phạm vi, tránh việc mọi bài kiểm thử đều khởi động toàn bộ ngữ cảnh.
- Thành phần phụ thuộc bên ngoài: Cơ sở dữ liệu, Redis, MQ có thể sử dụng Testcontainers hoặc test double.
- Giao diện Web: Sử dụng MockMvc hoặc WebTestClient để khẳng định mã trạng thái, thân phản hồi và tác dụng phụ.
- Mỗi lỗi được sửa phải bổ sung ít nhất một bài kiểm thử hồi quy.

## Bảo mật

- **Xác thực và phân quyền**: Spring Security ưu tiên dùng annotation cấp phương thức (`@PreAuthorize` / `@PostAuthorize`) hoặc cấu hình `SecurityFilterChain` tập trung; cấm viết tay kiểu kiểm tra `if (role.equals("ADMIN"))` trong Controller.
- **Vượt quyền (IDOR)**: Giao diện lấy tài nguyên theo id bắt buộc phải kiểm tra quyền sở hữu (`...where user_id = người dùng đang đăng nhập`), không thể chỉ dựa vào giả định "frontend sẽ không truyền id của người khác".
- **SQL Injection**: MyBatis thống nhất dùng `#{}` (biên dịch trước), cấm nối chuỗi bằng `${}`; JPA không dùng nối chuỗi cho JPQL; SQL gốc bắt buộc phải tham số hóa.
- **Giải tuần tự hóa (Deserialization)**: Cấm đưa dữ liệu bên ngoài vào `ObjectInputStream.readObject` nguyên bản; chuyển sang JSON (Jackson) + whitelist kiểu đa hình, cấm `enableDefaultTyping`.
- **XXE**: `DocumentBuilderFactory` bắt buộc phải thiết lập `disallow-doctype-decl` và `FEATURE_SECURE_PROCESSING`; tương tự đối với `SAXReader`, `XMLInputFactory`, `TransformerFactory`.
- **SSRF**: Trước khi phía máy chủ gửi yêu cầu URL phải thực hiện whitelist đích / từ chối địa chỉ mạng nội bộ và địa chỉ metadata.
- **Thông tin nhạy cảm**: Cấm xuất mật khẩu, token, số căn cước/CMND, số điện thoại đầy đủ ra log và phản hồi; thực hiện ẩn dữ liệu (masking) thống nhất tại tầng DTO; mã nghiệp vụ cấm dùng `printStackTrace()` (chuyển sang log có cấu trúc).
- **Mật khẩu và mã hóa**: Mật khẩu dùng bcrypt / argon2; hàm băm (digest) dùng từ SHA-256 trở lên và có salt; mã hóa đối xứng dùng AES-GCM; cấm dùng MD5, SHA-1, DES và chế độ ECB.
- **Phụ thuộc và chuỗi cung ứng**: Trước khi thêm phụ thuộc mới phải kiểm tra CVE và khóa phiên bản (phối hợp với `threat-modeling`); chạy OWASP dependency-check trong quá trình build.
- **Tải lên và đường dẫn**: Thực hiện whitelist + kiểm tra chuẩn hóa cho tên tệp và đường dẫn lưu xuống đĩa, cấm `new File(basePath + userInput)`.

## Quy ước thiết kế API

- **Thân phản hồi thống nhất**: Trả về theo envelope sẵn có của dự án (như `{code, message, data}`), không dùng lẫn lộn nhiều cấu trúc; mã lỗi được định nghĩa tập trung và có thể tra cứu.
- **Ngữ nghĩa mã trạng thái**: 400 lỗi tham số / 401 chưa xác thực / 403 không có quyền / 404 không tồn tại / 409 xung đột / 422 kiểm tra hợp lệ thất bại / 5xx lỗi phía máy chủ; **cấm trả về đồng loạt 200 rồi bọc lỗi bên trong**.
- **Phiên bản và tương thích**: Dùng phiên bản trên đường dẫn (`/api/v1`) hoặc trong header theo quy ước dự án; trường đã phát hành chỉ thêm mới chứ không sửa hay xóa, khi loại bỏ phải đánh dấu `@Deprecated` + kèm thông báo chuyển đổi.
- **Kiểm tra hợp lệ tham số**: Đặt `@Valid` + Bean Validation trên DTO; không chất đống câu lệnh `if` kiểm tra viết tay trong Controller.
- **Tính lũy đẳng**: Các giao diện ghi như đặt hàng, thanh toán và hỗ trợ thử lại phải hỗ trợ khóa lũy đẳng (`Idempotency-Key` hoặc khóa duy nhất nghiệp vụ).
- **Phân trang và sắp xếp**: Thống nhất tham số đầu vào và trường phản hồi; tập kết quả lớn dùng phân trang theo con trỏ (cursor pagination), tránh phân trang sâu.
- **Timeout và giới hạn tốc độ**: Các giao diện đối ngoại phải khai báo chính sách timeout và giới hạn tốc độ; giao diện xử lý hàng loạt phải giới hạn số bản ghi tối đa mỗi lần và chia mảnh.
- **Tài liệu**: Thay đổi giao diện phải đồng bộ chú thích OpenAPI (springdoc), yêu cầu/phản hồi mẫu có thể dùng trực tiếp để kiểm thử liên thông.
- **Phân công**: Quy chuẩn API chung lấy `api-design.md` làm chuẩn, mục này chỉ bổ sung các quy ước triển khai thực tế cho Java / Spring.

## JVM và hiệu năng

Ví dụ tham số chẩn đoán cơ bản, trước khi dùng cần xác nhận JDK trên môi trường production, bộ nhớ container và quy chuẩn vận hành:

```bash
# 堆内存
-Xms512m -Xmx2g

# Java 11+ 常用 GC
-XX:+UseG1GC

# GC 日志
-Xlog:gc*:file=gc.log:time,uptime:filecount=5,filesize=10m
```

Với các vấn đề hiệu năng, ưu tiên thu thập bằng chứng: thời gian phản hồi giao diện, thread dump, heap dump, log GC, truy vấn SQL chậm và chỉ số connection pool. Không có đường cơ sở (baseline) thì không được tuyên bố tối ưu có hiệu quả.

## Lệnh kiểm chứng

Chọn theo công cụ build của dự án:

```bash
mvn test
mvn verify
mvn spring-boot:run
./gradlew test
./gradlew build
./gradlew bootRun
```

## Tệp reference liên quan

- `code-generation`: Sinh mã Controller, Service, DTO, Repository và mã kiểm thử.
- `code-review`: Bổ sung kiểm tra tính đúng đắn, bảo mật, hiệu năng và đồng thời theo danh sách kiểm tra chuyên sâu Java.
- `test-generation` / `java-testing`: Sinh bài kiểm thử JUnit 5, Mockito, MockMvc, Testcontainers (chiến lược phân tầng và mẫu xem tại `java-testing.md`).
- `performance-benchmark`: JVM, GC, thread pool, thời gian phản hồi giao diện và đối chiếu benchmark (JMH).
- `api-design`: Quy chuẩn thiết kế API chung; mục «Quy ước thiết kế API» trong tệp này chỉ bổ sung phần triển khai trên Spring.
- `mysql-database`: Căn cứ đánh index, truy vấn SQL chậm, quy chuẩn phân trang và ghi hàng loạt.
- `threat-modeling`: Cổng rà soát trước khi thêm phụ thuộc, STRIDE và bảo mật chuỗi cung ứng.
- `production-readiness`: PRR sáu chiều, phát hành và rollback, giám sát cảnh báo và kiểm tra định kỳ.
- `architecture-decision`: Mẫu ghi chép quyết định cho các đánh đổi không thể đảo ngược như phân tầng / ranh giới module.
- `software-project`: Điều phối tổng thể vòng đời và sắp xếp giai đoạn từ yêu cầu đến bàn giao.
