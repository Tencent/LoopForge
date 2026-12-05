#!/usr/bin/env python3
# -*- coding: utf-8 -*-

"""
PPT Generator - Script tạo PPT thông minh
"""

from pptx import Presentation
from pptx.util import Inches, Pt, Emu
from pptx.enum.text import PP_ALIGN, MSO_ANCHOR
from pptx.enum.shapes import MSO_SHAPE
from pptx.oxml.ns import nsmap
from pptx.dml.color import RGBColor as RgbColor
import os

# Bảng màu
COLOR_PALETTES = {
    'midnight-executive': {
        'name': '午夜商务',
        'primary': (30, 39, 97),      # 1E2761 Xanh dương đậm
        'secondary': (202, 220, 252), # CADCFC Xanh băng
        'accent': (255, 255, 255),    # FFFFFF Trắng
        'bg_light': (255, 255, 255),  # Nền trắng
        'text': (30, 39, 97),         # Chữ xanh dương đậm
        'text_light': (107, 114, 128) # Chữ xám
    },
    'tech-dark': {
        'name': '科技深空',
        'primary': (13, 17, 23),      # 0D1117 Đen đậm
        'secondary': (22, 27, 34),     # 161B22 Xám đậm
        'accent': (88, 166, 255),      # 58A6FF Xanh công nghệ
        'bg_light': (255, 255, 255),
        'text': (240, 246, 252),      # Chữ trắng
        'text_light': (139, 148, 158) # Chữ xám
    },
    'coral-energy': {
        'name': '珊瑚活力',
        'primary': (249, 97, 103),    # F96167 Đỏ san hô
        'secondary': (249, 231, 149), # F9E795 Vàng kim
        'accent': (47, 60, 126),      # 2F3C7E Xanh biển đậm
        'bg_light': (255, 255, 255),
        'text': (31, 41, 55),         # Chữ xám đậm
        'text_light': (107, 114, 128)
    }
}

def create_presentation(title="演示文稿", subtitle="AI 智能生成", palette='midnight-executive', output_path=None):
    'Tạo bài thuyết trình'
    
    prs = Presentation()
    prs.slide_width = Inches(13.333)  # Màn hình rộng 16:9
    prs.slide_height = Inches(7.5)
    
    colors = COLOR_PALETTES.get(palette, COLOR_PALETTES['midnight-executive'])
    
    # 1. Trang bìa
    create_cover_slide(prs, title, subtitle, colors)
    
    # 2. Trang mục lục
    create_toc_slide(prs, colors)
    
    # 3. Trang nội dung 1 - Tổng quan
    create_content_slide(prs, "内容概览", [
        "第一个核心要点，包含详细说明内容",
        "第二个核心要点，展示关键信息",
        "第三个核心要点，补充相关细节"
    ], colors)
    
    # 4. Trang nội dung 2 - Hiển thị dữ liệu lớn
    create_big_number_slide(prs, "关键数据", [
        ("85%", "用户增长"),
        ("3.2倍", "效率提升"),
        ("200+", "客户数量")
    ], colors)
    
    # 5. Trang nội dung 3 - Danh sách ý chính
    create_content_slide(prs, "核心要点", [
        "要点一：突出重点内容和关键信息",
        "要点二：展示核心优势和独特价值",
        "要点三：阐述主要功能和解决方案",
        "要点四：强调实际效果和成果"
    ], colors)
    
    # 6. Trang nội dung 4 - Phân tích tình huống
    create_content_slide(prs, "案例分析", [
        "案例一：某科技公司通过智能系统提升效率 40%",
        "案例二：某电商平台月活跃用户突破 100 万",
        "案例三：某金融机构风险控制准确率提升至 98%"
    ], colors)
    
    # 7. Trang nội dung 5 - Tổng kết
    create_summary_slide(prs, [
        "核心价值：降本增效，提升竞争力",
        "关键优势：技术领先，服务专业",
        "未来展望：持续创新，合作共赢"
    ], colors)
    
    # 8. Trang kết thúc
    create_end_slide(prs, colors)
    
    # Lưu tệp
    if output_path is None:
        output_path = os.path.join(os.path.expanduser("~"), "Desktop", f"{title}.pptx")
    
    prs.save(output_path)
    print(f"✅ PPT 已生成: {output_path}")
    return output_path

def create_cover_slide(prs, title, subtitle, colors):
    'Tạo trang bìa'
    blank_layout = prs.slide_layouts[6]  # Bố cục trống
    slide = prs.slides.add_slide(blank_layout)
    
    # Nền tối
    background = slide.shapes.add_shape(
        MSO_SHAPE.RECTANGLE, 0, 0, prs.slide_width, prs.slide_height
    )
    background.fill.solid()
    background.fill.fore_color.rgb = RgbColor(*colors['primary'])
    background.line.fill.background()
    
    # Hình tròn trang trí - Góc trên bên phải
    circle1 = slide.shapes.add_shape(
        MSO_SHAPE.OVAL, Inches(9.5), Inches(-1.5), Inches(5), Inches(5)
    )
    circle1.fill.solid()
    circle1.fill.fore_color.rgb = RgbColor(*colors['secondary'])
    circle1.line.fill.background()
    
    # Hình tròn trang trí - Góc dưới bên trái
    circle2 = slide.shapes.add_shape(
        MSO_SHAPE.OVAL, Inches(-1), Inches(5), Inches(4), Inches(4)
    )
    circle2.fill.solid()
    circle2.fill.fore_color.rgb = RgbColor(*colors['secondary'])
    circle2.line.fill.background()
    
    # Tiêu đề chính
    title_box = slide.shapes.add_textbox(Inches(0.8), Inches(2.8), Inches(11.5), Inches(1.5))
    tf = title_box.text_frame
    tf.word_wrap = True
    p = tf.paragraphs[0]
    p.text = title
    p.font.size = Pt(48)
    p.font.bold = True
    p.font.color.rgb = RgbColor(*colors['accent'])
    p.alignment = PP_ALIGN.CENTER
    
    # Tiêu đề phụ
    if subtitle:
        subtitle_box = slide.shapes.add_textbox(Inches(0.8), Inches(4.5), Inches(11.5), Inches(0.8))
        tf = subtitle_box.text_frame
        p = tf.paragraphs[0]
        p.text = subtitle
        p.font.size = Pt(20)
        p.font.color.rgb = RgbColor(*colors['secondary'])
        p.alignment = PP_ALIGN.CENTER
    
    # Đường trang trí phía dưới
    line = slide.shapes.add_shape(
        MSO_SHAPE.RECTANGLE, Inches(5.5), Inches(5.8), Inches(2.5), Inches(0.05)
    )
    line.fill.solid()
    line.fill.fore_color.rgb = RgbColor(*colors['accent'])
    line.line.fill.background()

def create_toc_slide(prs, colors):
    'Tạo trang mục lục'
    blank_layout = prs.slide_layouts[6]
    slide = prs.slides.add_slide(blank_layout)
    
    # Nền trắng
    background = slide.shapes.add_shape(
        MSO_SHAPE.RECTANGLE, 0, 0, prs.slide_width, prs.slide_height
    )
    background.fill.solid()
    background.fill.fore_color.rgb = RgbColor(*colors['bg_light'])
    background.line.fill.background()
    
    # Tiêu đề trang
    title_box = slide.shapes.add_textbox(Inches(0.8), Inches(0.5), Inches(11.5), Inches(1))
    tf = title_box.text_frame
    p = tf.paragraphs[0]
    p.text = "目录"
    p.font.size = Pt(36)
    p.font.bold = True
    p.font.color.rgb = RgbColor(*colors['primary'])
    
    # Thanh trang trí bên trái
    bar = slide.shapes.add_shape(
        MSO_SHAPE.RECTANGLE, Inches(0.8), Inches(1.6), Inches(0.1), Inches(5)
    )
    bar.fill.solid()
    bar.fill.fore_color.rgb = RgbColor(*colors['primary'])
    bar.line.fill.background()
    
    # Mục trong mục lục
    toc_items = ["内容概览", "关键数据", "核心要点", "案例分析", "总结与展望"]
    for i, item in enumerate(toc_items):
        # Số thứ tự
        num_box = slide.shapes.add_textbox(Inches(1.2), Inches(1.8 + i * 0.9), Inches(0.6), Inches(0.6))
        tf = num_box.text_frame
        p = tf.paragraphs[0]
        p.text = f"0{i+1}"
        p.font.size = Pt(24)
        p.font.bold = True
        p.font.color.rgb = RgbColor(*colors['primary'])
        
        # Tiêu đề
        text_box = slide.shapes.add_textbox(Inches(2.0), Inches(1.8 + i * 0.9), Inches(9), Inches(0.6))
        tf = text_box.text_frame
        p = tf.paragraphs[0]
        p.text = item
        p.font.size = Pt(18)
        p.font.color.rgb = RgbColor(*colors['text'])
        
        # Đường phân cách
        if i < len(toc_items) - 1:
            line = slide.shapes.add_shape(
                MSO_SHAPE.RECTANGLE, Inches(2.0), Inches(2.5 + i * 0.9), Inches(9), Inches(0.01)
            )
            line.fill.solid()
            line.fill.fore_color.rgb = RgbColor(229, 229, 229)
            line.line.fill.background()

def create_content_slide(prs, title, content_list, colors):
    'Tạo trang nội dung'
    blank_layout = prs.slide_layouts[6]
    slide = prs.slides.add_slide(blank_layout)
    
    # Nền trắng
    background = slide.shapes.add_shape(
        MSO_SHAPE.RECTANGLE, 0, 0, prs.slide_width, prs.slide_height
    )
    background.fill.solid()
    background.fill.fore_color.rgb = RgbColor(*colors['bg_light'])
    background.line.fill.background()
    
    # Thanh trang trí phía trên
    top_bar = slide.shapes.add_shape(
        MSO_SHAPE.RECTANGLE, 0, 0, prs.slide_width, Inches(0.15)
    )
    top_bar.fill.solid()
    top_bar.fill.fore_color.rgb = RgbColor(*colors['primary'])
    top_bar.line.fill.background()
    
    # Tiêu đề trang
    title_box = slide.shapes.add_textbox(Inches(0.8), Inches(0.5), Inches(11.5), Inches(1))
    tf = title_box.text_frame
    p = tf.paragraphs[0]
    p.text = title
    p.font.size = Pt(32)
    p.font.bold = True
    p.font.color.rgb = RgbColor(*colors['primary'])
    
    # Nội dung
    content_box = slide.shapes.add_textbox(Inches(0.8), Inches(1.8), Inches(11.5), Inches(5))
    tf = content_box.text_frame
    tf.word_wrap = True
    
    for i, item in enumerate(content_list):
        if i == 0:
            p = tf.paragraphs[0]
        else:
            p = tf.add_paragraph()
        p.text = f"• {item}"
        p.font.size = Pt(18)
        p.font.color.rgb = RgbColor(*colors['text'])
        p.space_after = Pt(16)

def create_big_number_slide(prs, title, numbers, colors):
    'Tạo trang hiển thị dữ liệu lớn'
    blank_layout = prs.slide_layouts[6]
    slide = prs.slides.add_slide(blank_layout)
    
    # Nền trắng
    background = slide.shapes.add_shape(
        MSO_SHAPE.RECTANGLE, 0, 0, prs.slide_width, prs.slide_height
    )
    background.fill.solid()
    background.fill.fore_color.rgb = RgbColor(*colors['bg_light'])
    background.line.fill.background()
    
    # Thanh trang trí trên cùng
    top_bar = slide.shapes.add_shape(
        MSO_SHAPE.RECTANGLE, 0, 0, prs.slide_width, Inches(0.15)
    )
    top_bar.fill.solid()
    top_bar.fill.fore_color.rgb = RgbColor(*colors['primary'])
    top_bar.line.fill.background()
    
    # Tiêu đề trang
    title_box = slide.shapes.add_textbox(Inches(0.8), Inches(0.5), Inches(11.5), Inches(1))
    tf = title_box.text_frame
    p = tf.paragraphs[0]
    p.text = title
    p.font.size = Pt(32)
    p.font.bold = True
    p.font.color.rgb = RgbColor(*colors['primary'])
    
    # Thẻ dữ liệu
    card_width = Inches(3.5)
    card_height = Inches(2.8)
    start_x = Inches(0.8)
    start_y = Inches(2.2)
    gap = Inches(0.5)
    
    for i, (value, label) in enumerate(numbers):
        x = start_x + i * (card_width + gap)
        
        # Nền thẻ
        card = slide.shapes.add_shape(
            MSO_SHAPE.ROUNDED_RECTANGLE, x, start_y, card_width, card_height
        )
        card.fill.solid()
        card.fill.fore_color.rgb = RgbColor(*colors['primary'])
        card.line.fill.background()
        
        # Số liệu
        value_box = slide.shapes.add_textbox(x, start_y + Inches(0.6), card_width, Inches(1.2))
        tf = value_box.text_frame
        p = tf.paragraphs[0]
        p.text = value
        p.font.size = Pt(48)
        p.font.bold = True
        p.font.color.rgb = RgbColor(*colors['accent'])
        p.alignment = PP_ALIGN.CENTER
        
        # Nhãn
        label_box = slide.shapes.add_textbox(x, start_y + Inches(1.8), card_width, Inches(0.6))
        tf = label_box.text_frame
        p = tf.paragraphs[0]
        p.text = label
        p.font.size = Pt(16)
        p.font.color.rgb = RgbColor(*colors['secondary'])
        p.alignment = PP_ALIGN.CENTER

def create_summary_slide(prs, points, colors):
    'Tạo trang tổng kết'
    blank_layout = prs.slide_layouts[6]
    slide = prs.slides.add_slide(blank_layout)
    
    # Nền tối
    background = slide.shapes.add_shape(
        MSO_SHAPE.RECTANGLE, 0, 0, prs.slide_width, prs.slide_height
    )
    background.fill.solid()
    background.fill.fore_color.rgb = RgbColor(*colors['primary'])
    background.line.fill.background()
    
    # Tiêu đề trang
    title_box = slide.shapes.add_textbox(Inches(0.8), Inches(0.5), Inches(11.5), Inches(1))
    tf = title_box.text_frame
    p = tf.paragraphs[0]
    p.text = "总结"
    p.font.size = Pt(36)
    p.font.bold = True
    p.font.color.rgb = RgbColor(*colors['accent'])
    
    # Các ý chính
    for i, point in enumerate(points):
        # Chấm tròn số thứ tự
        circle = slide.shapes.add_shape(
            MSO_SHAPE.OVAL, Inches(0.8), Inches(1.8 + i * 1.2 + 0.1), Inches(0.4), Inches(0.4)
        )
        circle.fill.solid()
        circle.fill.fore_color.rgb = RgbColor(*colors['accent'])
        circle.line.fill.background()
        
        # Số thứ tự
        num_box = slide.shapes.add_textbox(Inches(0.8), Inches(1.8 + i * 1.2 + 0.05), Inches(0.4), Inches(0.4))
        tf = num_box.text_frame
        p = tf.paragraphs[0]
        p.text = str(i + 1)
        p.font.size = Pt(14)
        p.font.bold = True
        p.font.color.rgb = RgbColor(*colors['primary'])
        p.alignment = PP_ALIGN.CENTER
        
        # Văn bản
        text_box = slide.shapes.add_textbox(Inches(1.4), Inches(1.8 + i * 1.2), Inches(10.5), Inches(0.8))
        tf = text_box.text_frame
        p = tf.paragraphs[0]
        p.text = point
        p.font.size = Pt(20)
        p.font.color.rgb = RgbColor(*colors['accent'])

def create_end_slide(prs, colors):
    'Tạo trang kết thúc'
    blank_layout = prs.slide_layouts[6]
    slide = prs.slides.add_slide(blank_layout)
    
    # Nền tối
    background = slide.shapes.add_shape(
        MSO_SHAPE.RECTANGLE, 0, 0, prs.slide_width, prs.slide_height
    )
    background.fill.solid()
    background.fill.fore_color.rgb = RgbColor(*colors['primary'])
    background.line.fill.background()
    
    # Hình tròn trang trí
    circle = slide.shapes.add_shape(
        MSO_SHAPE.OVAL, Inches(4.5), Inches(2), Inches(4.5), Inches(4.5)
    )
    circle.fill.solid()
    circle.fill.fore_color.rgb = RgbColor(*colors['secondary'])
    circle.line.fill.background()
    
    # Lời kết
    end_box = slide.shapes.add_textbox(Inches(0), Inches(3.2), prs.slide_width, Inches(1.5))
    tf = end_box.text_frame
    p = tf.paragraphs[0]
    p.text = "谢谢观看"
    p.font.size = Pt(48)
    p.font.bold = True
    p.font.color.rgb = RgbColor(*colors['accent'])
    p.alignment = PP_ALIGN.CENTER


if __name__ == "__main__":
    # Tạo PPT mẫu
    output = create_presentation(
        title="AI发展趋势报告",
        subtitle="2026年度行业分析",
        palette='midnight-executive',
        output_path=None
    )
    print(f"\n📁 文件位置: {output}")
