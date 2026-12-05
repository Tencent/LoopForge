# Kỹ thuật phân tích — Khi nào nên dùng từng kỹ thuật

## Kiểm định giả thuyết

**Dùng khi:** So sánh hai nhóm để xác định sự khác biệt là có thật hay chỉ do ngẫu nhiên.

**Lựa chọn kỹ thuật:**
| Loại dữ liệu | Số nhóm | Kiểm định |
|--------------|---------|-----------|
| Liên tục | 2 | Kiểm định t (t-test, nếu phân phối chuẩn) hoặc Mann-Whitney |
| Liên tục | 3+ | ANOVA hoặc Kruskal-Wallis |
| Tỷ lệ | 2 | Chi-bình phương (Chi-square) hoặc Fisher chính xác (Fisher's exact) |
| Dữ liệu ghép cặp | 2 | Kiểm định t ghép cặp (Paired t-test) hoặc Wilcoxon có dấu (Wilcoxon signed-rank) |

**Đầu ra chính:**
- p-value (xác suất quan sát thấy sự khác biệt này do ngẫu nhiên)
- Độ lớn hiệu ứng (effect size — mức độ lớn của sự khác biệt: Cohen's d, tỷ số chênh [odds ratio])
- Khoảng tin cậy (khoảng chứa các giá trị thực hợp lý)

**Lưu ý cần tránh:**
- Mẫu lớn khiến mọi thứ đều trở nên "có ý nghĩa thống kê" — hãy tập trung vào độ lớn hiệu ứng
- So sánh nhiều lần làm tăng tỷ lệ dương tính giả
- Giả định phân phối chuẩn (dùng kiểm định phi tham số nếu giả định này bị vi phạm)

---

## Phân tích nhóm đồng hành (Cohort Analysis)

**Dùng khi:** Hiểu cách hành vi người dùng thay đổi theo thời gian, được phân khúc theo thời điểm họ bắt đầu.

**Các loại:**
- **Nhóm đồng hành giữ chân (Retention cohorts):** % người dùng vẫn hoạt động sau N ngày kể từ khi đăng ký
- **Nhóm đồng hành doanh thu (Revenue cohorts):** Doanh thu trên mỗi nhóm đồng hành theo thời gian
- **Nhóm đồng hành hành vi (Behavioral cohorts):** Mức độ chấp nhận tính năng theo từng nhóm đồng hành đăng ký

**Thiết lập:**
1. Xác định nhóm đồng hành (thường là tuần/tháng đăng ký)
2. Xác định sự kiện (đăng nhập, mua hàng, hành động cụ thể)
3. Xác định khung thời gian (ngày 1, 7, 30, 90)
4. Xây dựng ma trận: nhóm đồng hành × chu kỳ thời gian

**Đầu ra chính:**
- Đường cong giữ chân (biểu đồ đường theo từng nhóm đồng hành)
- So sánh nhóm đồng hành (các nhóm mới hơn có hoạt động tốt hơn không?)
- Quy luật thời gian cho đến khi xảy ra sự kiện

**Lưu ý cần tránh:**
- Sự chênh lệch quy mô nhóm (nhóm nhỏ = dữ liệu nhiều nhiễu)
- Tính mùa vụ (nhóm tháng 12 có hành vi khác biệt)
- Tính nhất quán của định nghĩa (thế nào được tính là "đang hoạt động"?)

---

## Phân tích phễu (Funnel Analysis)

**Dùng khi:** Hiểu quá trình chuyển đổi qua một quy trình nhiều bước.

**Thiết lập:**
1. Xác định các giai đoạn (truy cập -> đăng ký -> kích hoạt -> mua hàng)
2. Đếm số người dùng ở từng giai đoạn
3. Tính tỷ lệ rời bỏ giữa các giai đoạn

**Đầu ra chính:**
- Tỷ lệ chuyển đổi ở mỗi giai đoạn
- Những điểm rời bỏ lớn nhất
- So sánh phân khúc (phễu trên di động so với máy tính để bàn)

**Lưu ý cần tránh:**
- Khung thời gian (họ có chuyển đổi về sau không, hay chỉ là không chuyển đổi trong hôm nay?)
- Thứ tự giai đoạn (người dùng không phải lúc nào cũng đi theo lộ trình tuyến tính)
- Phân biệt định nghĩa "trong cùng một phiên" với "từng thực hiện bất kỳ lúc nào"

---

## Phân tích hồi quy (Regression Analysis)

**Dùng khi:** Hiểu yếu tố nào dự báo được kết quả đầu ra, đồng thời kiểm soát các yếu tố khác.

**Các loại:**
- **Tuyến tính (Linear):** Đầu ra liên tục (doanh thu, thời gian sử dụng)
- **Logistic:** Đầu ra nhị phân (rời bỏ/giữ chân, chuyển đổi/không chuyển đổi)
- **Poisson:** Đầu ra dạng đếm (lượt mua hàng, lượt đăng nhập)

**Đầu ra chính:**
- Hệ số hồi quy (tác động của từng biến khi giữ các biến khác không đổi)
- R² (mức độ phương sai được giải thích)
- Giá trị p (p-value) cho từng biến
- Biểu đồ phần dư (các giả định có được đáp ứng không?)

**Lưu ý cần tránh:**
- Đa cộng tuyến (các biến dự báo tương quan lẫn nhau)
- Sai lệch do bỏ sót biến (thiếu các biến kiểm soát quan trọng)
- Ngoại suy vượt quá phạm vi dữ liệu
- Quy kết quan hệ nhân quả từ dữ liệu quan sát

---

## Phân khúc / Phân cụm (Segmentation/Clustering)

**Dùng khi:** Khám phá các nhóm tự nhiên trong dữ liệu của bạn.

**Các kỹ thuật:**
- **K-means:** Đơn giản, nhanh, giả định các cụm có dạng hình cầu
- **Phân cụm phân cấp (Hierarchical):** Hiển thị mối quan hệ giữa các cụm, phù hợp cho việc khám phá
- **RFM:** Chuyên biệt cho kinh doanh (Gần đây [Recency], Tần suất [Frequency], Giá trị tiền tệ [Monetary])

**Quy trình:**
1. Chọn đặc trưng (yếu tố nào định nghĩa một phân khúc?)
2. Chuẩn hóa đặc trưng (để thang đo không chi phối kết quả)
3. Chọn số lượng cụm (phương pháp khuỷu tay [elbow method], điểm silhouette)
4. Lập hồ sơ từng cụm (điều gì khiến chúng khác biệt?)

**Đầu ra chính:**
- Hồ sơ cụm (các giá trị trung bình của mỗi phân khúc)
- Quy mô phân khúc
- Các đặc điểm phân biệt

**Lưu ý cần tránh:**
- Dữ liệu vào rác thì đầu ra rác (việc chọn đặc trưng rất quan trọng)
- Số lượng cụm mang tính chủ quan
- Độ ổn định (các cụm có giữ nguyên với các hạt giống ngẫu nhiên [random seed] khác nhau không?)

---

## Phát hiện bất thường (Anomaly Detection)

**Dùng khi:** Tìm các điểm dữ liệu khác thường cần được điều tra.

**Các phương pháp tiếp cận:**
- **Thống kê:** Các điểm nằm ngoài 2-3 độ lệch chuẩn
- **Phương pháp IQR:** Dưới Q1-1.5×IQR hoặc trên Q3+1.5×IQR
- **Isolation Forest:** Dành cho các bất thường đa biến
- **Quy tắc nghiệp vụ (Domain rules):** Doanh thu âm, ngày trong tương lai, giá trị bất khả thi

**Đầu ra chính:**
- Các bản ghi được gắn cờ kèm điểm số bất thường
- Ngữ cảnh (tại sao điểm này lại bất thường?)
- Mức độ nghiêm trọng (cách xa mức bình thường bao nhiêu?)

**Lưu ý cần tránh:**
- Tính mùa vụ (Black Friday không phải là bất thường)
- Xu hướng (tăng trưởng khiến mức "bình thường" cũ trông giống như bất thường)
- Dương tính giả (hãy điều tra kỹ trước khi hành động)

---

## Phân tích chuỗi thời gian (Time Series Analysis)

**Dùng khi:** Hiểu các quy luật trong dữ liệu theo thời gian.

**Các thành phần:**
- **Xu hướng (Trend):** Chiều hướng dài hạn
- **Tính mùa vụ (Seasonality):** Các quy luật lặp lại (hàng ngày, hàng tuần, hàng năm)
- **Nhiễu (Noise):** Biến động ngẫu nhiên

**Các kỹ thuật:**
- **Trung bình trượt (Moving averages):** Làm mượt nhiễu
- **Phân rã chuỗi (Decomposition):** Tách riêng xu hướng, mùa vụ, phần dư
- **So sánh cùng kỳ năm trước (Year-over-year):** So sánh với cùng kỳ năm ngoái

**Đầu ra chính:**
- Chiều hướng và độ mạnh của xu hướng
- Các quy luật mùa vụ đã được xác định
- Dự báo kèm dải bất định

**Lưu ý cần tránh:**
- So sánh các khoảng thời gian có độ dài khác nhau (số ngày trong các tháng khác nhau)
- Ngày lễ/sự kiện (diễn ra một lần so với lặp lại định kỳ)
- Đứt gãy cấu trúc (COVID, thay đổi sản phẩm)
