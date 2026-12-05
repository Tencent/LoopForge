# Định vị lỗi biên dịch ArkTS / ArkUI

Dùng cho lỗi kiểu ArkTS, chuyển đổi biên dịch ArkUI, tài nguyên và chữ ký SDK trong bản build thực tế. Trước tiên hãy theo [quy trình HarmonyOS](../harmonyos.md) để xác nhận SDK biên dịch thực tế, phiên bản tương thích, module và thế hệ quản lý trạng thái của dự án; văn bản lỗi trong bảng chỉ là manh mối tìm kiếm, không đảm bảo mọi SDK đều dùng cùng mã số hoặc cách diễn đạt.

## Cố định bằng chứng trước

1. Lưu lại tác vụ build thất bại đầu tiên, lỗi đầu tiên có vị trí mã nguồn cùng ngữ cảnh của nó. Hàng chục lỗi phía sau có thể bắt nguồn từ cùng một kiểu bị thiếu hoặc lệnh import sai.
2. Nhảy tới khai báo thực tế của ký hiệu bị lỗi: ưu tiên các tệp `.d.ts` / `.d.ets` mà dự án đang sử dụng, phiên bản phụ thuộc và đoạn mã đang hoạt động gần đó, rồi mới tra tài liệu chính thức của phiên bản tương ứng. Không lấy trang web mới nhất để ép đổi tên cho SDK cũ.
3. Phân biệt lỗi phân tích cú pháp, giới hạn ArkTS, giới hạn ArkUI DSL, không khớp kiểu giao diện và thiếu tài nguyên. Mỗi lần sửa một nguyên nhân gốc rễ, rồi chạy lại tác vụ đã thất bại ban đầu.
4. Không dựa vào `any` / `unknown`, ép kiểu khẳng định không có căn cứ, tắt kiểm tra hoặc giả mạo dữ liệu hệ thống để làm im lỗi. Bản thân `as T` không bị cấm tuyệt đối, nhưng nó không thể chứng minh dữ liệu bên ngoài là đúng, ngữ cảnh có tồn tại hay API có tương thích.

## Bảng tra cứu Lỗi → Định vị → Hướng sửa

| Văn bản lỗi hoặc triệu chứng | Định vị trước | Hướng sửa | Ranh giới bắt buộc đối chiếu |
|---|---|---|---|
| `arkts-no-any-unknown` | Tham số, callback, ranh giới JSON có bị thiếu kiểu miền nghiệp vụ hay không | Dùng kiểu callback của SDK, mô hình định danh hoặc generic có ràng buộc; xác thực trường sau khi phân tích cú pháp dữ liệu đầu vào bên ngoài | Quy tắc của `.ets` và `.ts` khác nhau; đổi kiểu sang `Object` sẽ không tự động khôi phục khả năng truy cập thành viên |
| `arkts-no-untyped-obj-literals` / `Object literal must correspond...` | Ngữ cảnh kiểu của phép gán, phần tử mảng, giá trị trả về, đối tượng lồng nhau | Khai báo interface/class định danh và thiết lập ngữ cảnh ở biến, tham số hoặc kiểu trả về; lớp có hành vi thì ưu tiên constructor | Kiểu có phương thức, kiểm soát truy cập hoặc ràng buộc khởi tạo chưa chắc khởi tạo được bằng object literal; không chỉ ép kiểu khẳng định ở lớp ngoài cùng |
| `arkts-no-obj-literals-as-types` | `{ x: number }` trong tham số hoặc giá trị trả về | Tách ra interface định danh; trường lồng nhau cũng tách thành interface | Chuyển cùng cấu trúc nội tuyến đó sang `type X = { ... }` chưa chắc giải quyết được giới hạn ArkTS |
| `Possibly null/undefined` / `T \| undefined is not assignable` | Nguồn thực sự có thể null và ranh giới bất đồng bộ sau khi kiểm tra | Sao chép sang biến cục bộ trước rồi mới kiểm tra null; ở nhánh bị thiếu thì return, chờ hoặc hiển thị trạng thái lỗi | Giá trị mặc định phải có ý nghĩa nghiệp vụ; không được dùng `!` để xóa bỏ cửa sổ chưa sẵn sàng hoặc thành phần đã bị hủy |
| `arkts-no-types-in-catch` / `Catch clause variable type annotation...` | Phân biệt `catch (err)` với Promise `.catch(callback)` | Bỏ chú thích kiểu ở biến catch của câu lệnh; chỉ đọc trường lỗi nghiệp vụ khi khế ước giao diện hỗ trợ | `.catch((err: BusinessError) => ...)` là tham số callback, không thể áp dụng máy móc quy tắc của câu lệnh |
| `arkts-no-utility-types` | Cụ thể utility type nào đang thất bại | Đổi các kiểu không được hỗ trợ như `Parameters` / `ReturnType` sang khế ước tường minh, giữ lại liên kết generic cần thiết | Quy tắc chính thức hỗ trợ `Partial`, `Required`, `Readonly`, `Record`; không thể kết luận cấm toàn bộ utility type, cũng không cần thoái hóa về `Function` / `Object[]` |
| `arkts-no-spread` / lỗi spread đối tượng | Là spread đối tượng hay spread mảng | Đối với đối tượng, dùng kiểu định danh để khởi tạo từng trường; khi sao chép cần giữ lại trường tùy chọn và ý nghĩa nghiệp vụ | Spread mảng có các trường hợp được hỗ trợ, không thay thế toàn cục; không dùng `Object.assign` để lách giới hạn tương tự |
| `@State` chỉ dùng được cho thành phần / decorator trạng thái không tương thích | Khai báo hiện tại là class thông thường, struct V1 hay struct V2 | Lớp thông thường dùng mô hình dữ liệu phù hợp; V1 giữ `@State/@Prop/@Link`, V2 giữ `@Local/@Param/@Event` | Không vì một lỗi mà di chuyển toàn bộ hệ thống trạng thái; ràng buộc truyền giá trị trong cùng thành phần và xuyên cấp thành phần là khác nhau |
| `@StorageLink ... default value` / suy luận `AppStorage.get` thất bại | Khóa lưu trữ, kiểu dữ liệu thực tế, ngữ nghĩa khi thiếu giá trị | Cung cấp giá trị khởi tạo tương thích cho liên kết; giao diện đọc bổ sung `get<T>` và xử lý `undefined` | `get` là đọc, `setOrCreate` là ghi, không thể hoán đổi; không đặt lại giá trị đã có mỗi lần vào trang; việc hỗ trợ null/undefined phụ thuộc vào phiên bản API |
| `string[] ... not assignable to IDataSource` | Hiện đang dùng `ForEach` hay `LazyForEach` | Danh sách nhỏ có thể dùng `ForEach` theo nhu cầu; tải lười thì triển khai khế ước nguồn dữ liệu, quản lý đăng ký và thông báo thay đổi | `IDataSource` rỗng vỏ hoặc ép kiểu mảng sẽ không thực hiện làm mới; tính ổn định của key và container cuộn cần đối chiếu riêng |
| `Implementation not allowed` / `Duplicate entry` | Vị trí cú pháp đầu tiên, phạm vi chứa UI DSL, điểm vào trang | Đặt UI trong ngữ cảnh hợp lệ như `build` / Builder; với điểm vào trùng lặp thì tách theo trách nhiệm trang hoặc bỏ `@Entry` thừa | Thông báo này không chỉ có một nguyên nhân; không được thêm `@Entry` cho mọi helper hoặc để `build()` trả về JSX |
| `fontColor does not exist on ColumnAttribute` / `Color.X does not exist` | Thành phần sở hữu thuộc tính chuỗi và lệnh import enum | Đặt thuộc tính văn bản lên thành phần hỗ trợ nó; màu sắc ưu tiên tài nguyên dự án hoặc giá trị enum đã xác minh | Không đoán tên tài nguyên hệ thống; tách riêng cảnh báo chủ đề và lỗi biên dịch để xử lý, không dùng giá trị mã hóa cứng để ghi đè chủ đề sản phẩm |
| `Context \| undefined` / hàm độc lập truy cập `this` | Có nhầm lẫn giữa UIContext, Ability Context và hàm thông thường hay không | Lấy UIContext từ đúng thành phần/cửa sổ; kiểm tra null xong mới truyền Context cần thiết; hàm thuần túy nhận phụ thuộc một cách tường minh | Kiểm tra không null không đồng nghĩa xác nhận kiểu con `UIAbilityContext`; khi cần kiểu con thì truyền vào từ Ability tương ứng |
| `void & Promise<Window>` / không khớp overload của Window | Nguồn import, kiểu Context, số lượng đối số truyền vào và overload cục bộ | Chọn overload Promise hoặc callback thực sự tồn tại, xử lý lỗi và vòng đời | `getLastWindow` có hai loại overload; không thể mặc định rằng `await` luôn không được hỗ trợ, càng không được bọc cho nó một Promise giả |
| `Rect.x` / `WindowProperties.size` không tồn tại | Có dùng lẫn `window.Rect`, `Size`, `TitleButtonRect`, `WindowProperties` hay không | Lấy trường theo khai báo thực tế, ví dụ `getWindowProperties().windowRect.width` | Rect thường dùng `left/top`; TitleButtonRect là kiểu độc lập, không thể giả định chỉ có rộng cao hoặc tùy tiện điền thêm tọa độ; đơn vị kích thước cũng cần đối chiếu |
| `AvoidArea` thiếu trường / callback vùng tránh không khớp | Là giá trị trả về của hệ thống, mô hình UI tự tạo, hay lớp bọc sự kiện `AvoidAreaOptions` | Đọc vùng do API trả về; với sự kiện thì lấy vùng và loại trước; khi chỉ cần chiều cao thì dùng trạng thái số học nghiệp vụ | `visible` bắt buộc trong một số khai báo, nhưng tài liệu chính thức chú thích là không có ý nghĩa thực tế; không coi nó là phán đoán hiển thị, không điền giá trị giả cho trạng thái hệ thống thực |
| Không thể gán `Resource` cho `string/number` | Thuộc tính đích nhận tham chiếu tài nguyên hay giá trị đã phân giải | Nếu chữ ký UI hỗ trợ Resource thì truyền trực tiếp; cần giá trị thực tế thì dùng giao diện ResourceManager tương ứng | Ép kiểu khẳng định và `.toString()` sẽ không phân giải tài nguyên; đối chiếu loại tài nguyên, overload API, đồng bộ/bất đồng bộ, thay đổi ngôn ngữ và chủ đề |
| Không khớp kiểu notification / display / breakpoint | Enum, đối tượng yêu cầu, callback có đến từ cùng một module và phiên bản hay không | Thống nhất nguồn kiểu công khai, giữ chữ ký chính xác và cùng một thực thể callback theo khai báo sự kiện | Không ép enum `as number`; giá trị trả về của `on()` thường không phải ID đăng ký, tham số `off()` theo khai báo của sự kiện đó; không đoán phạm vi thuộc về cấp module hay cấp thực thể của sự kiện |

## Bốn ví dụ dễ sửa sai

Dưới đây là các mẫu sửa lỗi, không phải ứng dụng độc lập. Sau khi đưa vào dự án đích cần build theo SDK thực tế; khi chưa có bằng chứng build thì chỉ được nêu rõ đã đối chiếu quy tắc hoặc chữ ký.

### Đối tượng định danh và generic giữ lại khế ước thực tế

```ts
interface Bounds {
  width: number;
  height: number;
}

function createBounds(width: number, height: number): Bounds {
  return { width: width, height: height };
}

function firstOrMissing<T>(items: T[]): T | undefined {
  return items.length === 0 ? undefined : items[0];
}

const bounds: Bounds = createBounds(120, 80);
const first: Bounds | undefined = firstOrMissing<Bounds>([bounds]);
if (first !== undefined) {
  console.info(`width=${first.width}`);
}
```

Đối tượng có ngữ cảnh rõ ràng; đầu ra generic vẫn liên kết với đầu vào. Template string là cú pháp hợp lệ thông dụng, không viết lại hàng loạt chỉ vì tài liệu cũ tuyên bố "không hỗ trợ".

### An toàn null không thể dựa vào phép kiểm tra vẫn còn hiệu lực về sau

Trước tiên lưu thành viên có thể null thành tham chiếu cục bộ rồi kiểm tra null trước khi sử dụng; qua ranh giới `await` còn phải kiểm tra tác vụ đã hết hạn chưa, thành phần còn tồn tại hay không. Kiểm tra null cục bộ chỉ giải quyết tính ổn định của kiểu và tham chiếu, không thể đảm bảo cửa sổ tầng dưới vẫn còn hiệu lực.

```ts
function formatTitle(title: string | undefined): string {
  if (title === undefined) {
    return '未命名'; // 仅用于业务允许的展示默认值。
  }
  return title.trim();
}
```

Đối với kết quả thanh toán, nội dung tệp hoặc thiếu năng lực hệ thống, thông thường nên trả về thất bại rõ ràng, không thể áp chuỗi rỗng/giá trị 0 để che giấu vấn đề.

### Đọc AppStorage không nên đổi thành ghi khởi tạo

```ts
// V1 AppStorage 场景；确认工程 SDK 支持该拼写。
const savedCount: number | undefined = AppStorage.get<number>('counter');
const countForDisplay: number = savedCount === undefined ? 0 : savedCount;
```

Ở đây chỉ đọc. Khi cần liên kết phản ứng thì mới dùng `@StorageLink/@StorageProp` theo thiết kế thành phần; khi cần tạo khóa mới chọn API ghi. Gọi `setOrCreate('counter', 0)` vô điều kiện trong vòng đời trang sẽ ghi đè trạng thái hiện có của người dùng. Không sao chép kiểu trả về sai của API ghi trong tài liệu cũ.

### Window dùng trực tiếp kiểu trả về trong khai báo

```ts
import { window } from '@kit.ArkUI';

function readWidth(win: window.Window): number {
  const rect: window.Rect = win.getWindowProperties().windowRect;
  return rect.width;
}

function readSystemTopInset(win: window.Window): number {
  const area: window.AvoidArea =
    win.getWindowAvoidArea(window.AvoidAreaType.TYPE_SYSTEM);
  return area.topRect.height;
}
```

Bên gọi chịu trách nhiệm về cửa sổ hợp lệ, tính khả dụng của API và xử lý ngoại lệ; giá trị trả về ở đây dùng đơn vị kích thước theo quy ước của giao diện cửa sổ, trước khi nối vào bố cục vp của UI cần chuyển đổi theo UIContext hiện tại. Không ngụy trang hình chữ nhật 0 cố định thành vùng tránh đã đọc, cũng không ép kiểu TitleButtonRect sang Rect.

## Xác minh sau khi sửa

- Chạy lại module/biến thể build đã thất bại ban đầu, xác nhận lỗi đầu tiên đã biến mất và không có lỗi kiểu/tài nguyên mới; chỉ khẳng định cấp độ build thực sự đã hoàn thành.
- Khi sửa tới trạng thái phản ứng, cửa sổ bất đồng bộ, bộ lắng nghe hoặc phân giải tài nguyên, cần bổ sung xác minh khi chạy tương ứng: vào trang đích, kích hoạt thay đổi, thoát ra vào lại; kiểm tra hủy liên kết đăng ký, bảo toàn trạng thái sẵn có, thay đổi chủ đề/ngôn ngữ/kích thước cửa sổ.
- Nếu liên quan đến API không tồn tại, hãy đối chiếu phiên bản tương thích và điều kiện năng lực, chọn cách triển khai tương đương hoặc nêu rõ khoảng trống; không thể bàn giao bằng cách catch im lặng, giả vờ thành công hoặc tự đổi tên phương thức.

## Tài liệu đối chiếu

Trang này được sắp xếp lại theo các trường hợp lỗi cũ và được hiệu chỉnh vào ngày 2026-10-08 đối chiếu với tài liệu chính thức cùng khai báo API 24 trên máy cục bộ; phiên bản của dự án đích vẫn được ưu tiên.

- [Quy tắc thích ứng từ TypeScript sang ArkTS](https://developer.huawei.com/consumer/cn/doc/harmonyos-guides/typescript-to-arkts-migration-guide): giới hạn về kiểu, catch, object literal và utility type.
- [Kiểu giao diện cửa sổ](https://developer.huawei.com/consumer/cn/doc/harmonyos-references/arkts-apis-window-i): Rect, AvoidArea, TitleButtonRect và các kiểu khác.
- [Hàm module cửa sổ](https://developer.huawei.com/consumer/cn/doc/harmonyos-references/arkts-apis-window-f): tham số ngữ cảnh và overload.
- [API quản lý trạng thái cấp ứng dụng](https://developer.huawei.com/consumer/cn/doc/harmonyos-references/ts-state-management): đọc, ghi AppStorage và sự khác biệt giữa các phiên bản.
