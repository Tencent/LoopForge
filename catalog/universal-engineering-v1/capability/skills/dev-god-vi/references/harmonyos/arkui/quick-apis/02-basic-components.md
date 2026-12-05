## 2. Thành phần cơ bản

> Nguồn: `hmos-arkui-develop-skill` phiên bản mới; tích hợp và phạm vi phiên bản xem tại [Cổng cơ sở tri thức](../index.md).


> **Chỉ mục thành phần**: `Text`, `Span`, `ImageSpan`, `SymbolSpan / SymbolGlyph`, `TextInput`, `TextArea`, `Button`, `Image`, `Slider`, `Toggle`, `Radio`, `Checkbox`, `CheckboxGroup`, `Progress`, `Rating`, `LoadingProgress`, `Search`, `Select`, `RichEditor`, `overlay`, `Tra cứu nhanh các thành phần cơ bản khác`

### Text

Thành phần hiển thị văn bản. Có thể chứa các thành phần con Span/ImageSpan/SymbolSpan.

**Khởi tạo:** `Text(content?: string | Resource, value?: TextOptions)`

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|------|------|------|--------|------|
| content | string \| Resource | Không | '' | Nội dung văn bản |
| value | TextOptions | Không | — | Tùy chọn khởi tạo API 11+ |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| .fontColor | `.fontColor(value: ResourceColor)` | — | Màu chữ |
| .fontSize | `.fontSize(value: Length)` | 16fp | Cỡ chữ |
| .fontWeight | `.fontWeight(value: FontWeight \| number \| string)` | Normal | Độ đậm chữ |
| .fontStyle | `.fontStyle(value: FontStyle)` | Normal | Kiểu chữ |
| .fontFamily | `.fontFamily(value: ResourceStr)` | 'HarmonyOS Sans' | Họ phông chữ |
| .letterSpacing | `.letterSpacing(value: number \| string)` | 0 | Khoảng cách ký tự |
| .textAlign | `.textAlign(value: TextAlign)` | Start | Căn lề ngang |
| .baselineOffset | `.baselineOffset(value: number \| ResourceStr)` | 0 | Độ lệch đường cơ sở |
| .decoration | `.decoration(value: DecorationStyleInterface)` | {type:None, color:Black, style:SOLID} | Đường trang trí |
| .textOverflow | `.textOverflow(value: {overflow: TextOverflow})` | Clip | Xử lý tràn văn bản |
| .maxLines | `.maxLines(value: number)` | Infinity | Số dòng tối đa |
| .lineHeight | `.lineHeight(value: number \| string)` | — | Chiều cao dòng |
| .textShadow | `.textShadow(value: ShadowOptions \| Array<ShadowOptions>)` | — | Đổ bóng chữ API 10+ |
| .minFontSize | `.minFontSize(value: number \| string)` | — | Cỡ chữ tối thiểu |
| .maxFontSize | `.maxFontSize(value: number \| string)` | — | Cỡ chữ tối đa |
| .copyOption | `.copyOption(value: CopyOptions)` | None | Tùy chọn sao chép API 9+ |
| .selection | `.selection(start: number, end: number)` | — | Vùng được chọn API 11+ |
| .ellipsisMode | `.ellipsisMode(value: EllipsisMode)` | END | Vị trí dấu lược bỏ API 11+ |
| .textCase | `.textCase(value: TextCase)` | - | Kiểu chữ hoa/thường. TextCase: Normal(0)/LowerCase(1)/UpperCase(2) |
| .fontFeature | `.fontFeature(value: string)` | — | Tính năng phông chữ API 12+ |
| .heightAdaptivePolicy | `.heightAdaptivePolicy(value: TextHeightAdaptivePolicy)` | MaxLines | Chiến lược tự thích ứng API 10+ |
| .textIndent | `.textIndent(value: Length)` | 0 | Thụt đầu dòng API 10+ |
| .wordBreak | `.wordBreak(value: WordBreak)` | BREAK_WORD | Quy tắc ngắt dòng API 11+ |
| .halfLeading | `.halfLeading(value: boolean)` | false | Căn giữa dọc API 12+ |
| .lineSpacing | `.lineSpacing(value: LineSpacingOptions)` | — | Khoảng cách dòng API 12+ |
| .caretColor | `.caretColor(value: ResourceColor)` | '#007DFF' | Màu tay cầm chọn API 14+ |
| .selectedBackgroundColor | `.selectedBackgroundColor(value: ResourceColor)` | — | Màu nền vùng được chọn API 14+ |
| .textSelectable | `.textSelectable(value: TextSelectableMode)` | — | Cho phép chọn văn bản API 12+ |
| .enableDataDetector | `.enableDataDetector(value: boolean)` | false | Nhận diện văn bản API 11+ |
| .lineBreakStrategy | `.lineBreakStrategy(value: LineBreakStrategy)` | GREEDY | Quy tắc xuống dòng API 12+ |
| .maxFontScale | `.maxFontScale(value: number \| Resource)` | — | Tỷ lệ phóng đại tối đa API 12+ |
| .minFontScale | `.minFontScale(value: number \| Resource)` | — | Tỷ lệ thu nhỏ tối thiểu API 12+ |
| .contentTransition | `.contentTransition(value: Optional\<ContentTransition\>)` | — | Hiệu ứng chuyển động API 20+ |
| .marqueeOptions | `.marqueeOptions(value: TextMarqueeOptions)` | — | Chữ chạy API 18+ |
| .enableHapticFeedback | `.enableHapticFeedback(value: boolean)` | — | Phản hồi xúc giác API 13+ |

> DecorationStyleInterface: `{ type: TextDecorationType, color?: ResourceColor, style?: TextDecorationStyle }`
> Enum TextDecorationType: Underline / Overline / LineThrough / None
> Enum TextDecorationStyle: SOLID / DOUBLE / DOTTED / DASHED / WAVY
>
> ShadowOptions: `{ radius: number, color?: ResourceColor, offsetX?: number, offsetY?: number }`

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onCopy | `.onCopy(event: (value: string) => void)` | Callback sao chép API 9+ |

---

### Span

Đoạn văn bản nội tuyến.

**Khởi tạo:** `Span(value: string | Resource)`

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| .fontColor | `.fontColor(value: ResourceColor)` | — | Màu chữ |
| .fontSize | `.fontSize(value: Length)` | 16fp | Cỡ chữ |
| .fontWeight | `.fontWeight(value: FontWeight \| number)` | Normal | Độ đậm chữ |
| .fontStyle | `.fontStyle(value: FontStyle)` | Normal | Kiểu chữ |
| .fontFamily | `.fontFamily(value: ResourceStr)` | — | Họ phông chữ |
| .decoration | `.decoration(value: DecorationStyleInterface)` | {type:None} | Đường trang trí |
| .letterSpacing | `.letterSpacing(value: number \| string)` | 0 | Khoảng cách ký tự |
| .textCase | `.textCase(value: TextCase)` | - | Kiểu chữ hoa/thường. TextCase: Normal(0)/LowerCase(1)/UpperCase(2) |
| .lineHeight | `.lineHeight(value: Length)` | — | Chiều cao dòng |
| .textShadow | `.textShadow(value: ShadowOptions \| Array<ShadowOptions>)` | — | Đổ bóng chữ API 10+ |

---

### ImageSpan

Hình ảnh nội tuyến trong văn bản.

**Khởi tạo:** `ImageSpan(value: ResourceStr | PixelMap)`

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| .verticalAlign | `.verticalAlign(value: ImageSpanAlignment)` | BOTTOM | Căn lề dọc |
| .objectFit | `.objectFit(value: ImageFit)` | Cover | Kiểu lấp đầy |
| .alt | `.alt(value: PixelMap)` | — | Ảnh giữ chỗ API 12+ |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onComplete | `.onComplete(event: () => void)` | Tải hoàn tất |
| .onError | `.onError(event: () => void)` | Tải thất bại |

---

### SymbolSpan / SymbolGlyph

Biểu tượng Symbol hệ thống.

**Khởi tạo:** `SymbolSpan(value: Resource)` / `SymbolGlyph(value?: Resource)`

**Phương thức thuộc tính (dùng chung cho cả hai):**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| .fontColor | `.fontColor(value: Array\<ResourceColor\>)` | — | Mảng màu |
| .fontSize | `.fontSize(value: Length)` | 16fp | Kích thước |
| .fontWeight | `.fontWeight(value: FontWeight \| number)` | Normal | Độ đậm chữ |
| .renderingStrategy | `.renderingStrategy(value: SymbolRenderingStrategy)` | — | Chiến lược kết xuất |
| .effectStrategy | `.effectStrategy(value: SymbolEffectStrategy)` | — | Chiến lược hiệu ứng động |

Phương thức bổ sung của SymbolGlyph: `.symbolEffect(effect: SymbolEffect, isActive?: boolean)`

---

### TextInput

Ô nhập văn bản một dòng.

**Khởi tạo:** `TextInput(value?: TextInputOptions)`

**TextInputOptions:**

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|------|------|------|--------|------|
| placeholder | ResourceStr | Không | — | Văn bản giữ chỗ |
| text | ResourceStr | Không | — | Nội dung nhập, hỗ trợ $$ |
| controller | TextInputController | Không | — | Bộ điều khiển |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| .type | `.type(value: InputType)` | Normal | Kiểu nhập liệu |
| .placeholderColor | `.placeholderColor(value: ResourceColor)` | Theo chủ đề | Màu văn bản giữ chỗ |
| .placeholderFont | `.placeholderFont(value?: Font)` | — | Phông chữ văn bản giữ chỗ |
| .enterKeyType | `.enterKeyType(value: EnterKeyType)` | Done | Loại phím Enter |
| .caretColor | `.caretColor(value: ResourceColor)` | '#007DFF' | Màu con trỏ |
| .maxLength | `.maxLength(value: number)` | Infinity | Số ký tự tối đa |
| .fontColor | `.fontColor(value: ResourceColor)` | — | Màu chữ |
| .fontSize | `.fontSize(value: Length)` | 16fp | Cỡ chữ |
| .fontStyle | `.fontStyle(value: FontStyle)` | Normal | Kiểu chữ |
| .fontWeight | `.fontWeight(value: FontWeight \| number \| string)` | Normal | Độ đậm chữ |
| .fontFamily | `.fontFamily(value: ResourceStr)` | 'HarmonyOS Sans' | Họ phông chữ |
| .showPasswordIcon | `.showPasswordIcon(value: boolean)` | true | Biểu tượng chế độ mật khẩu |
| .copyOption | `.copyOption(value: CopyOptions)` | LocalDevice | Tùy chọn sao chép |
| .textAlign | `.textAlign(value: TextAlign)` | Start | Cách căn lề |
| .inputFilter | `.inputFilter(value: ResourceStr, error?: Callback\<string\>)` | — | Bộ lọc regex API 8+ |
| .style | `.style(value: TextInputStyle \| TextContentStyle)` | Default | Phong cách ô nhập liệu API 9+ |
| .showUnderline | `.showUnderline(value: boolean)` | false | Đường gạch dưới API 10+ |
| .selectedBackgroundColor | `.selectedBackgroundColor(value: ResourceColor)` | — | Màu nền vùng được chọn API 10+ |
| .caretStyle | `.caretStyle(value: CaretStyle)` | - | Kiểu con trỏ API 10+. CaretStyle={width:Length mặc định 2vp, color mặc định #ff007dff} |
| .showCounter | `.showCounter(value: boolean)` | false | Bộ đếm số ký tự API 10+ |
| .counterType | `.counterType(value: InputCounterType)` | — | Loại bộ đếm API 11+ |
| .enableKeyboardOnFocus | `.enableKeyboardOnFocus(value: boolean)` | true | Bật bàn phím khi lấy tiêu điểm API 10+ |
| .selectionMenuHidden | `.selectionMenuHidden(value: boolean)` | false | Ẩn menu chọn văn bản API 12+ |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onChange | `.onChange(event: (value: string) => void)` | Thay đổi văn bản |
| .onSubmit | `.onSubmit(event: (enterKey: EnterKeyType) => void)` | Gửi bằng phím Enter |
| .onEditChange | `.onEditChange(event: (isEditing: boolean) => void)` | Thay đổi trạng thái chỉnh sửa |
| .onCopy | `.onCopy(event: (value: string) => void)` | Sao chép API 9+ |
| .onCut | `.onCut(event: (value: string) => void)` | Cắt API 9+ |
| .onPaste | `.onPaste(event: (value: string) => void)` | Dán API 9+ |

---

### TextArea

Ô nhập văn bản nhiều dòng.

**Khởi tạo:** `TextArea(value?: TextAreaOptions)`

**TextAreaOptions:**

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|------|------|------|--------|------|
| placeholder | ResourceStr | Không | — | Văn bản giữ chỗ |
| text | ResourceStr | Không | — | Nội dung nhập, hỗ trợ $$ |
| controller | TextAreaController | Không | — | Bộ điều khiển |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| .placeholderColor | `.placeholderColor(value: ResourceColor)` | Theo chủ đề | Màu văn bản giữ chỗ |
| .placeholderFont | `.placeholderFont(value?: Font)` | — | Phông chữ văn bản giữ chỗ |
| .textAlign | `.textAlign(value: TextAlign)` | Start | Căn lề văn bản |
| .caretColor | `.caretColor(value: ResourceColor)` | '#007DFF' | Màu con trỏ |
| .fontColor | `.fontColor(value: ResourceColor)` | — | Màu chữ |
| .fontSize | `.fontSize(value: Length)` | 16fp | Cỡ chữ |
| .fontStyle | `.fontStyle(value: FontStyle)` | Normal | Kiểu chữ |
| .fontWeight | `.fontWeight(value: FontWeight \| number)` | Normal | Độ đậm chữ |
| .fontFamily | `.fontFamily(value: ResourceStr)` | 'HarmonyOS Sans' | Họ phông chữ |
| .copyOption | `.copyOption(value: CopyOptions)` | LocalDevice | Tùy chọn sao chép |
| .barState | `.barState(value: BarState)` | Auto | Trạng thái thanh cuộn |
| .maxLength | `.maxLength(value: number)` | Infinity | Số ký tự tối đa |
| .showCounter | `.showCounter(value: boolean)` | false | Bộ đếm số ký tự API 10+ |
| .enableKeyboardOnFocus | `.enableKeyboardOnFocus(value: boolean)` | true | Bật bàn phím khi lấy tiêu điểm |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onChange | `.onChange(event: (value: string) => void)` | Thay đổi văn bản |
| .onSubmit | `.onSubmit(event: (enterKey: EnterKeyType) => void)` | Phím Enter API 18+ |
| .onCopy / .onCut / .onPaste | Tương tự TextInput | — |

---

### Button

Thành phần nút bấm. Có thể chứa một thành phần con duy nhất.

**Khởi tạo:**

```typescript
Button(options: ButtonOptions)                          // 含子组件
Button(label?: ResourceStr, options?: ButtonOptions)     // 文本按钮
Button()                                                 // 空按钮
```

**ButtonOptions:**

| Tham số | Kiểu | Bắt buộc | Giá trị mặc định | Mô tả |
|------|------|------|--------|------|
| type | ButtonType | Không | ROUNDED_RECTANGLE | Hình dạng nút |
| stateEffect | boolean | Không | true | Hiệu ứng trạng thái nhấn |
| buttonStyle | ButtonStyleMode | Không | EMPHASIZED | Chế độ kiểu nút API 11+ |
| controlSize | ControlSize | Không | NORMAL | Kích thước API 11+ |
| role | ButtonRole | Không | NORMAL | Vai trò API 12+ |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Giá trị mặc định | Mô tả |
|------|------|--------|------|
| .type | `.type(value: ButtonType)` | ROUNDED_RECTANGLE | Hình dạng nút |
| .fontSize | `.fontSize(value: Length)` | Theo controlSize | Cỡ chữ |
| .fontColor | `.fontColor(value: ResourceColor)` | Màu trắng | Màu chữ |
| .fontWeight | `.fontWeight(value: FontWeight \| number \| string)` | 500 | Độ đậm chữ |
| .fontStyle | `.fontStyle(value: FontStyle)` | Normal | Kiểu chữ API 8+ |
| .stateEffect | `.stateEffect(value: boolean)` | true | Hiệu ứng khi nhấn |
| .fontFamily | `.fontFamily(value: string \| Resource)` | 'HarmonyOS Sans' | Họ phông chữ API 8+ |
| .labelStyle | `.labelStyle(value: LabelStyle)` | — | Kiểu văn bản nhãn API 10+ |
| .buttonStyle | `.buttonStyle(value: ButtonStyleMode)` | EMPHASIZED | Kiểu dáng API 11+ |
| .controlSize | `.controlSize(value: ControlSize)` | NORMAL | Kích thước API 11+ |
| .role | `.role(value: ButtonRole)` | NORMAL | Vai trò API 12+ |
| .contentModifier | `.contentModifier(modifier: ContentModifier\<ButtonConfiguration\>)` | — | Tùy chỉnh nội dung API 12+ |
| .minFontScale | `.minFontScale(value: number \| Resource)` | — | Tỷ lệ thu nhỏ tối thiểu API 18+ |
| .maxFontScale | `.maxFontScale(value: number \| Resource)` | — | Tỷ lệ phóng đại tối đa API 18+ |

---
### Image

Thành phần hình ảnh.

**Hàm tạo:** `Image(src: PixelMap | ResourceStr | DrawableDescriptor)` hoặc `Image(src, imageAIOptions?)` API 12+

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|------|------|------|--------|------|
| src | PixelMap \| ResourceStr \| DrawableDescriptor | Có | — | Nguồn dữ liệu hình ảnh |
| imageAIOptions | ImageAIOptions | Không | — | Tùy chọn phân tích AI (API 12+) |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|------|------|--------|------|
| .alt | `.alt(value: string \| Resource \| PixelMap)` | null | Ảnh giữ chỗ |
| .objectFit | `.objectFit(value: ImageFit)` | Cover | Kiểu lấp đầy |
| .objectRepeat | `.objectRepeat(value: ImageRepeat)` | NoRepeat | Kiểu lặp lại |
| .interpolation | `.interpolation(value: ImageInterpolation)` | Low | Hiệu ứng nội suy |
| .renderMode | `.renderMode(value: ImageRenderMode)` | Original | Chế độ kết xuất |
| .sourceSize | `.sourceSize(value: ImageSourceSize)` | — | Kích thước giải mã |
| .fillColor | `.fillColor(value: ResourceColor)` | — | Màu tô (chỉ SVG) |
| .autoResize | `.autoResize(value: boolean)` | false | Tự động thu phóng |
| .syncLoad | `.syncLoad(value: boolean)` | false | Tải đồng bộ (API 8+) |
| .colorFilter | `.colorFilter(value: ColorFilter \| DrawingColorFilter)` | — | Bộ lọc màu (API 9+) |
| .autoPlay | `.autoPlay(value: boolean)` | true | Tự động phát ảnh động (API 11+) |
| .resizable | `.resizable(value: ResizableOptions)` | — | Có thể kéo giãn (API 11+) |
| .copyOption | `.copyOption(value: CopyOptions)` | None | Tùy chọn sao chép (API 9+) |
| .fitOriginalSize | `.fitOriginalSize(value: boolean)` | false | Theo kích thước ảnh nguồn |
| .matchTextDirection | `.matchTextDirection(value: boolean)` | false | Theo hướng văn bản |
| .imageMatrix | `.imageMatrix(value: ImageMatrix)` | — | Ma trận biến đổi (API 15+) |
| .enableAnalyzer | `.enableAnalyzer(value: boolean)` | false | Phân tích hình ảnh AI (API 12+) |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onComplete | `.onComplete(event: (result: ImageLoadResult) => void)` | Tải thành công |
| .onError | `.onError(event: (error: ImageError) => void)` | Tải thất bại |
| .onFinish | `.onFinish(event: () => void)` | Phát xong ảnh động (API 11+) |

> ImageLoadResult: `{ width: number, height: number, componentWidth: number, componentHeight: number, loadingStatus: number }`
> ImageError: `{ componentWidth: number, componentHeight: number, message: string }`

---

### Slider

Thanh trượt chọn giá trị.

**Hàm tạo:** `Slider(options?: SliderOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|------|------|------|--------|------|
| value | number | Không | 0 | Giá trị hiện tại |
| min | number | Không | 0 | Giá trị nhỏ nhất |
| max | number | Không | 100 | Giá trị lớn nhất |
| step | number | Không | 1 | Bước nhảy |
| style | SliderStyle | Không | OutSet | Kiểu dáng |
| direction | Axis | Không | Horizontal | Hướng |
| reverse | boolean | Không | false | Có đảo ngược không |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|------|------|--------|------|
| .blockColor | `.blockColor(value: ResourceColor)` | — | Màu con trượt |
| .trackColor | `.trackColor(value: ResourceColor)` | — | Màu thanh rãnh |
| .selectedColor | `.selectedColor(value: ResourceColor)` | — | Màu phần đã chọn |
| .showSteps | `.showSteps(value: boolean)` | false | Hiển thị bước nhảy |
| .showTips | `.showTips(value: boolean)` | false | Hiển thị gợi ý |
| .trackThickness | `.trackThickness(value: Length)` | — | Độ dày thanh rãnh |
| .blockSize | `.blockSize(value: Size)` | — | Kích thước con trượt |
| .blockBorderColor | `.blockBorderColor(value: ResourceColor)` | — | Màu viền con trượt |
| .blockBorderWidth | `.blockBorderWidth(value: Length)` | 0 | Độ rộng viền con trượt |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onChange | `.onChange(event: (value: number, mode: SliderChangeMode) => void)` | Giá trị thay đổi |

> Callback onChange: `(value: number, mode: SliderChangeMode) => void`
> Enum SliderChangeMode: Begin / Moving / End / Click

---

### Toggle

Thành phần chuyển đổi dạng công tắc/hộp kiểm/nút bấm.

**Hàm tạo:** `Toggle(options: ToggleOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|------|------|------|--------|------|
| type | ToggleType | Có | Switch | Loại (Checkbox/Switch/Button) |
| isOn | boolean | Không | false | Trạng thái bật/tắt, hỗ trợ $$ |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|------|------|--------|------|
| .selectedColor | `.selectedColor(value: ResourceColor)` | — | Màu khi được chọn |
| .switchPointColor | `.switchPointColor(value: ResourceColor)` | — | Màu nút tròn của Switch |
| .switchStyle | `.switchStyle(value: SwitchStyle)` | — | Kiểu Switch (API 12+) |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onChange | `.onChange(event: (isOn: boolean) => void)` | Trạng thái thay đổi |

---

### Radio

Nút chọn đơn.

**Hàm tạo:** `Radio(options: RadioOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|------|------|------|--------|------|
| value | string | Có | — | Định danh Radio hiện tại |
| group | string | Có | — | Tên nhóm |
| indicatorType | RadioIndicatorType | Không | — | Loại chỉ báo |
| indicatorBuilder | CustomBuilder | Không | — | Chỉ báo tùy chỉnh |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|------|------|--------|------|
| .checked | `.checked(value: boolean)` | false | Trạng thái được chọn, hỗ trợ $$ |
| .radioStyle | `.radioStyle(value?: RadioStyle)` | — | Kiểu dáng |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onChange | `.onChange(event: (isChecked: boolean) => void)` | Trạng thái chọn thay đổi |

---

### Checkbox

Hộp kiểm.

**Hàm tạo:** `Checkbox(options?: CheckboxOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|------|------|------|--------|------|
| name | string | Không | — | Tên |
| group | string | Không | — | Nhóm |
| indicatorBuilder | CustomBuilder | Không | — | Chỉ báo tùy chỉnh |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|------|------|--------|------|
| .select | `.select(value: boolean)` | false | Trạng thái được chọn, hỗ trợ $$ |
| .selectedColor | `.selectedColor(value: ResourceColor)` | — | Màu khi được chọn |
| .unselectedColor | `.unselectedColor(value: ResourceColor)` | — | Màu khi chưa chọn |
| .mark | `.mark(value: MarkStyle)` | - | Kiểu dấu tích. MarkStyle={strokeColor mặc định White, size:Length, strokeWidth mặc định 2} |
| .shape | `.shape(value: CheckBoxShape)` | - | Hình dạng. CheckBoxShape (API 11+): CIRCLE(0)/ROUNDED_SQUARE(1) |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onChange | `.onChange(event: (value: boolean) => void)` | Trạng thái chọn thay đổi |

---

### CheckboxGroup

Nhóm hộp kiểm.

**Hàm tạo:** `CheckboxGroup(options?: CheckboxGroupOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|------|------|------|--------|------|
| group | string | Không | — | Tên nhóm |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|------|------|--------|------|
| .selectAll | `.selectAll(value: boolean)` | false | Chọn tất cả, hỗ trợ $$ |
| .selectedColor | `.selectedColor(value: ResourceColor)` | — | Màu khi được chọn |
| .unselectedColor | `.unselectedColor(value: ResourceColor)` | — | Màu khi chưa chọn |
| .mark | `.mark(value: MarkStyle)` | - | Kiểu dấu tích. MarkStyle={strokeColor mặc định White, size:Length, strokeWidth mặc định 2} |
| .checkboxShape | `.checkboxShape(value: CheckBoxShape)` | - | Hình dạng. CheckBoxShape (API 11+): CIRCLE(0)/ROUNDED_SQUARE(1) |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onChange | `.onChange(event: (value: CheckboxGroupResult) => void)` | Callback khi thay đổi, CheckboxGroupResult: `{ name: Array<string>, status: SelectStatus }`, SelectStatus: 0=All (Chọn tất cả), 1=Part (Một phần), 2=None (Không chọn mục nào) |

---

### Progress

Thanh tiến trình.

**Hàm tạo:** `Progress(options: ProgressOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|------|------|------|--------|------|
| value | number | Có | — | Giá trị hiện tại |
| total | number | Không | 100 | Tổng giá trị |
| type | ProgressType | Không | Linear | Loại |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|------|------|--------|------|
| .value | `.value(value: number)` | — | Giá trị hiện tại |
| .color | `.color(value: ResourceColor \| LinearGradient)` | — | Màu tiến trình |
| .style | `.style(value: ProgressStyleOptions)` | — | Kiểu dáng |
| .backgroundColor | `.backgroundColor(value: ResourceColor)` | — | Màu nền |

---

### Rating

Thành phần đánh giá sao.

**Hàm tạo:** `Rating(options?: RatingOptions)`

**RatingOptions:**

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|------|------|------|--------|------|
| rating | number | Không | 0 | Giá trị đánh giá hiện tại |
| indicator | boolean | Không | false | Chỉ dùng làm chỉ báo hay không (không thể tương tác) |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|------|------|--------|------|
| .stars | `.stars(value: number)` | 5 | Số lượng sao |
| .stepSize | `.stepSize(value: number)` | 0.5 | Bước nhảy |
| .starStyle | `.starStyle(value: StarStyleOptions)` | — | Kiểu sao, StarStyleOptions: `{ backgroundUri: ResourceStr, foregroundUri: ResourceStr, secondaryUri?: ResourceStr }` |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onChange | `.onChange(event: (value: number) => void)` | Điểm đánh giá thay đổi |

---

### LoadingProgress

Chỉ báo tiến trình đang tải.

**Hàm tạo:** `LoadingProgress()`

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|------|------|--------|------|
| .color | `.color(value: ResourceColor)` | — | Màu sắc |
| .enableLoading | `.enableLoading(value: boolean)` | true | Bật trạng thái đang tải |

---

### Search

Thành phần ô tìm kiếm.

**Hàm tạo:** `Search(options?: SearchOptions)`

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|------|------|------|--------|------|
| value | ResourceStr | Không | — | Nội dung tìm kiếm, hỗ trợ $$ |
| placeholder | ResourceStr | Không | — | Văn bản giữ chỗ |
| icon | string | Không | — | Biểu tượng tìm kiếm |
| controller | SearchController | Không | — | Bộ điều khiển |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|------|------|--------|------|
| .searchButton | `.searchButton(value: ResourceStr, option?)` | — | Nút tìm kiếm |
| .placeholderColor | `.placeholderColor(value: ResourceColor)` | — | Màu văn bản giữ chỗ |
| .placeholderFont | `.placeholderFont(value?: Font)` | — | Phông chữ văn bản giữ chỗ |
| .textFont | `.textFont(value?: Font)` | — | Phông chữ văn bản |
| .textAlign | `.textAlign(value: TextAlign)` | — | Căn chỉnh văn bản |
| .copyOption | `.copyOption(value: CopyOptions)` | — | Tùy chọn sao chép |
| .searchIcon | `.searchIcon(value: SearchIconOptions)` | — | Kiểu biểu tượng tìm kiếm |
| .cancelButton | `.cancelButton(value: CancelButtonOptions)` | — | Kiểu nút hủy |
| .fontColor | `.fontColor(value: ResourceColor)` | — | Màu chữ |
| .caretStyle | `.caretStyle(value: CaretStyle)` | - | Kiểu con trỏ (API 10+). CaretStyle={width:Length mặc định 2vp, color mặc định #ff007dff} |
| .selectedBackgroundColor | `.selectedBackgroundColor(value: ResourceColor)` | — | Màu nền vùng được chọn |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onSubmit | `.onSubmit(event: (value: string) => void)` | Gửi tìm kiếm |
| .onChange | `.onChange(event: (value: string) => void)` | Nội dung thay đổi |
| .onCopy | `.onCopy(event: (value: string) => void)` | Sao chép |
| .onCut | `.onCut(event: (value: string) => void)` | Cắt |

---

### Select

Menu chọn thả xuống.

**Hàm tạo:** `Select(options: Array<SelectOption>)`

> Hàm tạo Select: `Select(options: Array<SelectOption>)`
> Mỗi SelectOption: `{ value: string, icon?: ResourceStr, symbolIcon?: SymbolGlyphModifier }`
> ⚠️ Truyền vào một mảng chứ không phải một đối tượng đơn lẻ: `Select([{ value: 'A' }, { value: 'B' }])`

**SelectOption:**

| Tham số | Kiểu | Bắt buộc | Mặc định | Mô tả |
|------|------|------|--------|------|
| value | ResourceStr | Có | — | Văn bản tùy chọn |
| icon | ResourceStr | Không | — | Biểu tượng tùy chọn |
| symbolIcon | SymbolGlyphModifier | Không | — | Biểu tượng ký hiệu tùy chọn |

**Phương thức thuộc tính:**

| Phương thức | Chữ ký | Mặc định | Mô tả |
|------|------|--------|------|
| .selected | `.selected(value: number \| Resource)` | — | Chỉ mục được chọn |
| .value | `.value(value: ResourceStr)` | — | Văn bản hiển thị |
| .controlSize | `.controlSize(value: ControlSize)` | — | Kích thước |
| .font | `.font(value: Font)` | — | Phông chữ |
| .fontColor | `.fontColor(value: ResourceColor)` | — | Màu chữ |
| .selectedOptionBgColor | `.selectedOptionBgColor(value: ResourceColor)` | — | Màu nền mục được chọn |
| .selectedOptionFontColor | `.selectedOptionFontColor(value: ResourceColor)` | — | Màu chữ mục được chọn |
| .optionBgColor | `.optionBgColor(value: ResourceColor)` | — | Màu nền tùy chọn |
| .optionFontColor | `.optionFontColor(value: ResourceColor)` | — | Màu chữ tùy chọn |
| .space | `.space(value: number)` | — | Khoảng cách |

**Sự kiện:**

| Sự kiện | Chữ ký | Mô tả |
|------|------|------|
| .onSelect | `.onSelect(event: (index: number, value?: string) => void)` | Callback khi chọn |

---
### Tra cứu nhanh các thành phần cơ bản khác

| Thành phần | Chữ ký khởi tạo | Phương thức thuộc tính | Sự kiện |
|------|---------|---------|------|
| **Divider** | `Divider()` | `.vertical(bool)` `.color(color)` `.strokeWidth(Length)` `.lineCap(LineCapStyle)` | — |
| **Blank** | `Blank(min?: number\|string)` | `.color(ResourceColor)` | — |
| **Marquee** | `Marquee({start, step?:6, loop?:-1, fromStart?:true, src})` | `.fontColor()` `.fontSize()` `.fontWeight()` `.allowScale()` | `.onStart()` `.onBounce()` `.onFinish()` |
| **ImageAnimator** | `ImageAnimator()` | `.images(Array<ImageAnimatorInfo>)` `.state(AnimationStatus)` `.duration(number)` `.reverse(boolean)` `.fillMode(FillMode)` `.iterations(number)` | `.onStart()` `.onFinish()` `.onRepeat()` |
| **ToolBarItem** | `ToolBarItem(options?: {placement?, content?, icon?, action?})` | — API 20+ | — |
| **RichEditor** | `RichEditor({controller: RichEditorController})` | `.fontSize()` `.fontColor()` `.fontWeight()` | `.onReady()` `.onChange()` |

> **Lưu ý về RichEditor:** Bắt buộc phải truyền tham số `controller`, không được khởi tạo rỗng. `controller: RichEditorController = new RichEditorController()`

### Lưu ý về phương thức dùng chung

| Phương thức | Chữ ký | Lưu ý |
|------|------|------|
| **.overlay** | `.overlay(value: string \| CustomBuilder \| ComponentContent, options?)` | Văn bản có thể truyền trực tiếp string; UI tùy chỉnh truyền các giá trị được hỗ trợ như Builder, không được truyền kết quả thực thi của biểu thức thành phần. Ví dụ định nghĩa trước `@Builder overlayFn() { Text('label') }`, sau đó gọi `.overlay(this.overlayFn)` |

---
