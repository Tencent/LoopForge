#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
Trình tạo PPT phong cách minh họa MBE
Buổi học đầu tiên cho tân sinh viên đại học
"""

from pptx import Presentation
from pptx.util import Inches, Pt
from pptx.dml.color import RGBColor
from pptx.enum.text import PP_ALIGN, MSO_ANCHOR
from pptx.enum.shapes import MSO_SHAPE
import os

# Bảng màu phong cách MBE
MBE_COLORS = {
    'bg': RGBColor(255, 255, 255),        # Nền trắng
    'border': RGBColor(0, 0, 0),          # Viền đen
    'text': RGBColor(26, 26, 26),         # Chữ xám đậm
    'yellow': RGBColor(255, 214, 0),      # Vàng tươi
    'purple': RGBColor(156, 39, 176),     # Tím sáng
    'red': RGBColor(244, 67, 54),         # Đỏ tươi
    'blue': RGBColor(33, 150, 243),       # Xanh da trời
    'green': RGBColor(76, 175, 80),       # Xanh lá cây
    'orange': RGBColor(255, 152, 0),       # Màu cam
    'gray': RGBColor(128, 128, 128),       # Màu xám
}

def add_decorative_elements(slide, prs, colors_list):
    'Thêm phần tử trang trí'
    # Hình tròn màu vàng ở góc dưới bên phải
    circle = slide.shapes.add_shape(
        MSO_SHAPE.OVAL, 
        Inches(10.5), Inches(5.5), 
        Inches(3), Inches(3)
    )
    circle.fill.solid()
    circle.fill.fore_color.rgb = MBE_COLORS['yellow']
    # Không viền
    circle.line.fill.background()
    
    # Hình tròn màu tím ở góc trên bên trái
    circle2 = slide.shapes.add_shape(
        MSO_SHAPE.OVAL,
        Inches(-0.5), Inches(-0.5),
        Inches(2), Inches(2)
    )
    circle2.fill.solid()
    circle2.fill.fore_color.rgb = MBE_COLORS['purple']
    circle2.line.fill.background()
    
    # Ngôi sao trang trí ở giữa (thay bằng hình tròn nhỏ)
    for i, (x, y) in enumerate([(11, 1.5), (11.5, 2.5), (10.8, 3.5)]):
        star = slide.shapes.add_shape(
            MSO_SHAPE.OVAL,
            Inches(x), Inches(y),
            Inches(0.3), Inches(0.3)
        )
        star.fill.solid()
        star.fill.fore_color.rgb = colors_list[i % len(colors_list)]
        star.line.fill.background()

def create_mbe_ppt(output_path=None):
    'Tạo PPT phong cách MBE'
    prs = Presentation()
    prs.slide_width = Inches(13.333)
    prs.slide_height = Inches(7.5)
    
    # ===== Trang 1: Trang bìa =====
    slide = prs.slides.add_slide(prs.slide_layouts[6])
    
    # Nền trắng
    bg = slide.shapes.add_shape(MSO_SHAPE.RECTANGLE, 0, 0, prs.slide_width, prs.slide_height)
    bg.fill.solid()
    bg.fill.fore_color.rgb = MBE_COLORS['bg']
    bg.line.fill.background()
    
    # Hình tròn trang trí
    add_decorative_elements(slide, prs, [MBE_COLORS['yellow'], MBE_COLORS['purple'], MBE_COLORS['red']])
    
    # Tiêu đề chính
    title_box = slide.shapes.add_textbox(Inches(0.8), Inches(2), Inches(8), Inches(1.5))
    tf = title_box.text_frame
    tf.word_wrap = True
    p = tf.paragraphs[0]
    p.text = "大学新生开学第一课"
    p.font.size = Pt(48)
    p.font.bold = True
    p.font.name = 'Microsoft YaHei'
    p.font.color.rgb = MBE_COLORS['text']
    
    # Tiêu đề phụ
    sub_box = slide.shapes.add_textbox(Inches(0.8), Inches(3.5), Inches(8), Inches(0.8))
    tf = sub_box.text_frame
    p = tf.paragraphs[0]
    p.text = "开启精彩的大学之旅"
    p.font.size = Pt(24)
    p.font.name = 'Microsoft YaHei'
    p.font.color.rgb = MBE_COLORS['gray']
    
    # Trang trí bên phải - vùng nhân vật hoạt hình (thay thế bằng hình khối)
    # Đầu nhân vật
    head = slide.shapes.add_shape(
        MSO_SHAPE.OVAL,
        Inches(10), Inches(2.5),
        Inches(1.5), Inches(1.5)
    )
    head.fill.solid()
    head.fill.fore_color.rgb = MBE_COLORS['yellow']  # Áo vàng = phần đầu (biểu diễn đơn giản)
    head.line.color.rgb = MBE_COLORS['border']
    head.line.width = Pt(3)
    
    # Thân nhân vật
    body = slide.shapes.add_shape(
        MSO_SHAPE.ROUNDED_RECTANGLE,
        Inches(9.5), Inches(4),
        Inches(2.5), Inches(2)
    )
    body.fill.solid()
    body.fill.fore_color.rgb = MBE_COLORS['blue']
    body.line.color.rgb = MBE_COLORS['border']
    body.line.width = Pt(3)
    
    # Bong bóng hội thoại
    bubble = slide.shapes.add_shape(
        MSO_SHAPE.ROUNDED_RECTANGLE,
        Inches(8.5), Inches(1.8),
        Inches(2), Inches(0.8)
    )
    bubble.fill.solid()
    bubble.fill.fore_color.rgb = MBE_COLORS['bg']
    bubble.line.color.rgb = MBE_COLORS['border']
    bubble.line.width = Pt(2)
    
    bubble_text = slide.shapes.add_textbox(Inches(8.7), Inches(1.9), Inches(1.6), Inches(0.6))
    tf = bubble_text.text_frame
    p = tf.paragraphs[0]
    p.text = "Hello!"
    p.font.size = Pt(14)
    p.font.bold = True
    p.font.color.rgb = MBE_COLORS['text']
    
    # Thông tin phía dưới
    bottom_box = slide.shapes.add_textbox(Inches(0.8), Inches(6.5), Inches(5), Inches(0.5))
    tf = bottom_box.text_frame
    p = tf.paragraphs[0]
    p.text = "2026年秋季学期"
    p.font.size = Pt(14)
    p.font.color.rgb = MBE_COLORS['gray']
    
    # ===== Trang 2: Mục lục =====
    slide = prs.slides.add_slide(prs.slide_layouts[6])
    bg = slide.shapes.add_shape(MSO_SHAPE.RECTANGLE, 0, 0, prs.slide_width, prs.slide_height)
    bg.fill.solid()
    bg.fill.fore_color.rgb = MBE_COLORS['bg']
    bg.line.fill.background()
    
    # Trang trí
    add_decorative_elements(slide, prs, [MBE_COLORS['green'], MBE_COLORS['orange'], MBE_COLORS['purple']])
    
    # Tiêu đề
    title_box = slide.shapes.add_textbox(Inches(0.8), Inches(0.5), Inches(5), Inches(1))
    tf = title_box.text_frame
    p = tf.paragraphs[0]
    p.text = "今日议程"
    p.font.size = Pt(36)
    p.font.bold = True
    p.font.name = 'Microsoft YaHei'
    p.font.color.rgb = MBE_COLORS['text']
    
    # Mục trong mục lục
    toc_items = [
        ("01", "认识校园", MBE_COLORS['yellow']),
        ("02", "学业规划", MBE_COLORS['purple']),
        ("03", "校园生活", MBE_COLORS['red']),
        ("04", "人际关系", MBE_COLORS['blue']),
        ("05", "未来展望", MBE_COLORS['green']),
    ]
    
    for i, (num, text, color) in enumerate(toc_items):
        y = 1.8 + i * 1
        
        # Vòng tròn số thứ tự
        circle = slide.shapes.add_shape(
            MSO_SHAPE.OVAL,
            Inches(0.8), Inches(y),
            Inches(0.7), Inches(0.7)
        )
        circle.fill.solid()
        circle.fill.fore_color.rgb = color
        circle.line.fill.background()
        
        # Chữ số thứ tự
        num_box = slide.shapes.add_textbox(Inches(0.8), Inches(y + 0.1), Inches(0.7), Inches(0.5))
        tf = num_box.text_frame
        p = tf.paragraphs[0]
        p.text = num
        p.font.size = Pt(16)
        p.font.bold = True
        p.font.color.rgb = MBE_COLORS['bg']
        p.alignment = PP_ALIGN.CENTER
        
        # Văn bản
        text_box = slide.shapes.add_textbox(Inches(1.8), Inches(y + 0.1), Inches(5), Inches(0.5))
        tf = text_box.text_frame
        p = tf.paragraphs[0]
        p.text = text
        p.font.size = Pt(20)
        p.font.name = 'Microsoft YaHei'
        p.font.color.rgb = MBE_COLORS['text']
    
    # Vùng hình minh họa trang trí bên phải
    illustration_box = slide.shapes.add_shape(
        MSO_SHAPE.ROUNDED_RECTANGLE,
        Inches(8.5), Inches(1.5),
        Inches(4), Inches(5)
    )
    illustration_box.fill.solid()
    illustration_box.fill.fore_color.rgb = RGBColor(245, 245, 245)
    illustration_box.line.color.rgb = MBE_COLORS['border']
    illustration_box.line.width = Pt(2)
    
    # ===== Trang 3: Làm quen khuôn viên trường =====
    slide = prs.slides.add_slide(prs.slide_layouts[6])
    bg = slide.shapes.add_shape(MSO_SHAPE.RECTANGLE, 0, 0, prs.slide_width, prs.slide_height)
    bg.fill.solid()
    bg.fill.fore_color.rgb = MBE_COLORS['bg']
    bg.line.fill.background()
    
    add_decorative_elements(slide, prs, [MBE_COLORS['purple'], MBE_COLORS['red'], MBE_COLORS['blue']])
    
    # Vùng nội dung bên trái
    title_box = slide.shapes.add_textbox(Inches(0.8), Inches(0.5), Inches(6), Inches(1))
    tf = title_box.text_frame
    p = tf.paragraphs[0]
    p.text = "认识校园"
    p.font.size = Pt(36)
    p.font.bold = True
    p.font.name = 'Microsoft YaHei'
    p.font.color.rgb = MBE_COLORS['text']
    
    # Các ý chính nội dung
    points = [
        ("教学楼分布", "了解各学院教学楼位置"),
        ("图书馆资源", "海量藏书与电子资源"),
        ("食堂指南", "各校区美食推荐"),
        ("校园地图", "快速熟悉校园环境"),
    ]
    
    colors = [MBE_COLORS['yellow'], MBE_COLORS['purple'], MBE_COLORS['red'], MBE_COLORS['blue']]
    for i, (title, desc) in enumerate(points):
        y = 1.8 + i * 1.2
        
        # Chấm tròn màu
        dot = slide.shapes.add_shape(
            MSO_SHAPE.OVAL,
            Inches(0.8), Inches(y + 0.1),
            Inches(0.4), Inches(0.4)
        )
        dot.fill.solid()
        dot.fill.fore_color.rgb = colors[i]
        dot.line.fill.background()
        
        # Tiêu đề
        t_box = slide.shapes.add_textbox(Inches(1.4), Inches(y), Inches(5), Inches(0.5))
        tf = t_box.text_frame
        p = tf.paragraphs[0]
        p.text = title
        p.font.size = Pt(18)
        p.font.bold = True
        p.font.name = 'Microsoft YaHei'
        p.font.color.rgb = MBE_COLORS['text']
        
        # Mô tả
        d_box = slide.shapes.add_textbox(Inches(1.4), Inches(y + 0.4), Inches(5), Inches(0.5))
        tf = d_box.text_frame
        p = tf.paragraphs[0]
        p.text = desc
        p.font.size = Pt(14)
        p.font.name = 'Microsoft YaHei'
        p.font.color.rgb = MBE_COLORS['gray']
    
    # Hình minh họa bên phải
    ill_box = slide.shapes.add_shape(
        MSO_SHAPE.ROUNDED_RECTANGLE,
        Inches(8), Inches(1.2),
        Inches(4.8), Inches(5.5)
    )
    ill_box.fill.solid()
    ill_box.fill.fore_color.rgb = RGBColor(250, 250, 250)
    ill_box.line.color.rgb = MBE_COLORS['border']
    ill_box.line.width = Pt(2)
    
    # Nội dung minh họa - sơ đồ đơn giản tòa nhà khuôn viên trường
    building = slide.shapes.add_shape(
        MSO_SHAPE.ROUNDED_RECTANGLE,
        Inches(9.5), Inches(3),
        Inches(2), Inches(2.5)
    )
    building.fill.solid()
    building.fill.fore_color.rgb = MBE_COLORS['blue']
    building.line.color.rgb = MBE_COLORS['border']
    building.line.width = Pt(2)
    
    # Cột cờ
    flag = slide.shapes.add_shape(
        MSO_SHAPE.RECTANGLE,
        Inches(10.9), Inches(2.2),
        Inches(0.1), Inches(0.8)
    )
    flag.fill.solid()
    flag.fill.fore_color.rgb = MBE_COLORS['border']
    flag.line.fill.background()
    
    # ===== Trang 4: Kế hoạch học tập =====
    slide = prs.slides.add_slide(prs.slide_layouts[6])
    bg = slide.shapes.add_shape(MSO_SHAPE.RECTANGLE, 0, 0, prs.slide_width, prs.slide_height)
    bg.fill.solid()
    bg.fill.fore_color.rgb = MBE_COLORS['bg']
    bg.line.fill.background()
    
    add_decorative_elements(slide, prs, [MBE_COLORS['orange'], MBE_COLORS['green'], MBE_COLORS['yellow']])
    
    # Tiêu đề
    title_box = slide.shapes.add_textbox(Inches(0.8), Inches(0.5), Inches(6), Inches(1))
    tf = title_box.text_frame
    p = tf.paragraphs[0]
    p.text = "学业规划"
    p.font.size = Pt(36)
    p.font.bold = True
    p.font.name = 'Microsoft YaHei'
    p.font.color.rgb = MBE_COLORS['text']
    
    # Nội dung
    content_box = slide.shapes.add_textbox(Inches(0.8), Inches(1.8), Inches(6), Inches(5))
    tf = content_box.text_frame
    tf.word_wrap = True
    
    items = [
        "• 制定学习目标与学期计划",
        "• 合理安排课程与时间",
        "• 善用图书馆与自习室",
        "• 积极参加学术讲座",
        "• 培养自主学习能力",
    ]
    
    for i, item in enumerate(items):
        if i == 0:
            p = tf.paragraphs[0]
        else:
            p = tf.add_paragraph()
        p.text = item
        p.font.size = Pt(18)
        p.font.name = 'Microsoft YaHei'
        p.font.color.rgb = MBE_COLORS['text']
        p.space_after = Pt(20)
    
    # Bên phải
    ill_box = slide.shapes.add_shape(
        MSO_SHAPE.ROUNDED_RECTANGLE,
        Inches(8), Inches(1.2),
        Inches(4.8), Inches(5.5)
    )
    ill_box.fill.solid()
    ill_box.fill.fore_color.rgb = RGBColor(250, 250, 250)
    ill_box.line.color.rgb = MBE_COLORS['border']
    ill_box.line.width = Pt(2)
    
    # ===== Trang 5: Tổng kết =====
    slide = prs.slides.add_slide(prs.slide_layouts[6])
    bg = slide.shapes.add_shape(MSO_SHAPE.RECTANGLE, 0, 0, prs.slide_width, prs.slide_height)
    bg.fill.solid()
    bg.fill.fore_color.rgb = MBE_COLORS['purple']
    bg.line.fill.background()
    
    # Trang trí
    for i, (x, y, color) in enumerate([
        (1, 1, MBE_COLORS['yellow']),
        (11, 0.5, MBE_COLORS['red']),
        (10, 5.5, MBE_COLORS['blue']),
    ]):
        c = slide.shapes.add_shape(MSO_SHAPE.OVAL, Inches(x), Inches(y), Inches(2), Inches(2))
        c.fill.solid()
        c.fill.fore_color.rgb = color
        c.fill.fore_color.brightness = 0.3
        c.line.fill.background()
    
    # Tiêu đề
    title_box = slide.shapes.add_textbox(Inches(0), Inches(2.5), Inches(13.333), Inches(1.5))
    tf = title_box.text_frame
    p = tf.paragraphs[0]
    p.text = "祝大家大学生活愉快！"
    p.font.size = Pt(44)
    p.font.bold = True
    p.font.name = 'Microsoft YaHei'
    p.font.color.rgb = MBE_COLORS['bg']
    p.alignment = PP_ALIGN.CENTER
    
    # Tiêu đề phụ
    sub_box = slide.shapes.add_textbox(Inches(0), Inches(4.2), Inches(13.333), Inches(1))
    tf = sub_box.text_frame
    p = tf.paragraphs[0]
    p.text = "开启属于你的精彩篇章"
    p.font.size = Pt(24)
    p.font.name = 'Microsoft YaHei'
    p.font.color.rgb = RGBColor(220, 200, 255)
    p.alignment = PP_ALIGN.CENTER
    
    # Lưu
    if output_path is None:
        output_path = os.path.join(os.path.expanduser("~"), "Desktop", "大学新生开学第一课.pptx")
    
    prs.save(output_path)
    print(f"✅ MBE风格PPT已生成: {output_path}")
    return output_path

if __name__ == "__main__":
    output = create_mbe_ppt()
    print(f"\n📁 文件位置: {output}")
