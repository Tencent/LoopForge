## 11. Hộp thoại / Menu / Modal

> Nguồn: `hmos-arkui-develop-skill` phiên bản mới; xem tích hợp và phạm vi phiên bản tại [Cổng cơ sở tri thức](../index.md).


> **Chỉ mục thành phần**: `API Hộp thoại`, `Menu`, `Popup`, `Modal`

### API Hộp thoại

| API | Chữ ký | Tham số cốt lõi |
|-----|------|---------|
| **AlertDialog** | `AlertDialog.show(options)` | `{title?, message, alignment?, primaryButton?, secondaryButton?, buttons?[]}` |
| **ActionSheet** | `ActionSheet.show(options)` | `{title, message?, confirm, cancel?, sheets: SheetInfo[]}` |
| **CustomDialog** | `new CustomDialogController(options)` | `{builder, alignment?, autoCancel?, customStyle?}`; gọi `.open()` `.close()` |
| **Toast** | `promptAction.showToast({message, duration?, bottom?})` | `{message, duration?, bottom?, showMode?}` |
| **DatePickerDialog** | `DatePickerDialog.show(options)` | `{start?, end?, selected?, lunar?, onDateAccept?: (value: Date) => void, onDateChange?: (value: Date) => void}` |
| **TimePickerDialog** | `TimePickerDialog.show(options)` | `{selected?, useMilitaryTime?, onAccept?: (value: TimePickerResult) => void}` |
| **TextPickerDialog** | `TextPickerDialog.show(options)` | `{range, selected?, onAccept?: (value: TextPickerResult) => void}` |
| **CalendarPickerDialog** | `CalendarPickerDialog.show(options)` | `{selected?, onAccept?: (value: Date) => void, onCancel?, onChange?: (value: Date) => void}` |

**Cấu trúc nút AlertDialog:**

> **Cấu trúc nút**: `{ value: string, action?: () => void, enabled?: boolean, defaultFocus?: boolean, style?: DialogButtonStyle }`
> ⚠️ Dùng `value`, không dùng `text` (AI thường viết nhầm thành text)

- Các phần tử trong primaryButton/secondaryButton và mảng buttons của AlertDialog dùng **`value`** chứ không phải `text`: `{ value: '确定', action: () => {} }`
- Danh sách tùy chọn của ActionSheet dùng **`sheets`** chứ không phải `buttons`, mỗi tùy chọn dùng **`title`** chứ không phải `text`: `{ title: '选项', icon?, action }`
- Trường confirm cũng có định dạng `{ value, action }`

### Mẫu sử dụng CustomDialogController (2 bước)

Bước 1: Định nghĩa thành phần hộp thoại bằng decorator @CustomDialog
```typescript
@CustomDialog
struct MyDialog {
  controller: CustomDialogController
  
  build() {
    Column() {
      Text('对话框内容')
      Button('关闭')
        .onClick(() => { this.controller.close() })
    }
  }
}
```

Bước 2: Tạo controller trong thành phần cha và gọi sử dụng
```typescript
@Component
struct Parent {
  dialogController: CustomDialogController = new CustomDialogController({
    builder: MyDialog(),
    alignment: DialogAlignment.Center,
    autoCancel: true,
    customStyle: false
  })
  
  build() {
    Button('打开弹窗')
      .onClick(() => { this.dialogController.open() })
  }
}
```

> Ví dụ này minh họa mẫu V1 Controller; quyền sở hữu giữa controller và hộp thoại cũng như cách tương thích V2 tuân theo phiên bản mục tiêu. Với yêu cầu mới, có thể cân nhắc PromptAction/ComponentContent, không bắt buộc phải thay thế toàn bộ mã nguồn hiện có.

### Menu

| Thành phần/Phương thức | Chữ ký | Tham số cốt lõi |
|-----------|------|---------|
| **MenuItem** | `MenuItem(options)` | `{content, startIcon?, endIcon?, ...}`; các thuộc tính như selected/onChange tra cứu riêng theo thuộc tính thành phần |
| **MenuItemGroup** | `MenuItemGroup(options)` | `{header?, footer?}` |
| **.bindMenu** | `.bindMenu(content: MenuElement[] \| CustomBuilder)` | Gắn kết menu |
| **.bindContextMenu** | `.bindContextMenu(content, responseType)` | Menu chuột phải/nhấn giữ, responseType: `ResponseType.LongPress` / `ResponseType.RightClick` |

### Popup

| Phương thức | Chữ ký | Tham số cốt lõi |
|------|------|---------|
| **.bindPopup** | `.bindPopup(show: boolean, options)` | `{message, placement?, offset?, showInSubWindow?, mask?, onStateChange?}` |

> **Lưu ý callback bindPopup:** Tham số của callback `onStateChange` là **đối tượng** `{ isVisible: boolean }`, không phải boolean nguyên thủy. Cách viết đúng: `onStateChange: (event: PopupStateEvent) => { this.show = event.isVisible }`

### Modal

| Phương thức | Chữ ký | Tham số cốt lõi |
|------|------|---------|
| **.bindSheet** | `.bindSheet($$isShow, builder, options?)` | options: `{detents?, height?, preferType?, dragBar?, backgroundColor?, blurStyle?, title?, showInSubWindow?, enableOutsideInteractive?, onWillDismiss?, onWillAppear?, onAppear?, onWillDisappear?, onDisappear?}`. Lưu ý: không có trường `sheetSize`, hãy dùng `detents` hoặc `height` |
| **.bindContentCover** | `.bindContentCover(isShow, builder, options?)` | `{modalTransition?}` |

> `$$this.showXxx` là cú pháp ràng buộc hai chiều tùy chọn khi được hỗ trợ; bindSheet ở API 24 cũng khai báo tham số boolean. Nếu tự quản lý trạng thái, cần ghi ngược đúng sự kiện đóng của framework để tránh tình trạng trạng thái và hiển thị bảng (sheet) không đồng bộ.

---
