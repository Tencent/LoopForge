#!/usr/bin/env node

/**
 * PPT Generator - Script tạo PPT thông minh
 * Sử dụng pptxgenjs để tạo PPT chuyên nghiệp
 */

const PptxGenJS = require('pptxgenjs');
const fs = require('fs');
const path = require('path');

// Bảng màu
const COLOR_PALETTES = {
  'midnight-executive': {
    name: 'Doanh nhân nửa đêm',
    primary: '1E2761',
    secondary: 'CADCFC',
    accent: 'FFFFFF',
    bgLight: 'FFFFFF',
    bgDark: '0D1117',
    text: '1E2761',
    textLight: '6B7280'
  },
  'tech-dark': {
    name: 'Công nghệ không gian sâu',
    primary: '0D1117',
    secondary: '161B22',
    accent: '58A6FF',
    bgLight: 'FFFFFF',
    bgDark: '0D1117',
    text: 'F0F6FC',
    textLight: '8B949E'
  },
  'coral-energy': {
    name: 'San hô năng động',
    primary: 'F96167',
    secondary: 'F9E795',
    accent: '2F3C7E',
    bgLight: 'FFFFFF',
    text: '1F2937',
    textLight: '6B7280'
  },
  'warm-terracotta': {
    name: 'Gốm ấm tối giản',
    primary: 'B85042',
    secondary: 'E7E8D1',
    accent: 'A7BEAE',
    bgLight: 'FDFBF7',
    text: '3D3D3D',
    textLight: '6B7280'
  },
  'ocean-gradient': {
    name: 'Đại dương chuyển sắc',
    primary: '065A82',
    secondary: '1C7293',
    accent: '21295C',
    bgLight: 'FFFFFF',
    bgDark: '065A82',
    text: '065A82',
    textLight: '6B7280'
  },
  'charcoal-minimal': {
    name: 'Xám than tối giản',
    primary: '36454F',
    secondary: 'F2F2F2',
    accent: '212121',
    bgLight: 'FFFFFF',
    text: '36454F',
    textLight: '8B949E'
  },
  'teal-trust': {
    name: 'Xanh ngọc tin cậy',
    primary: '028090',
    secondary: '00A896',
    accent: '02C39A',
    bgLight: 'FFFFFF',
    text: '065A60',
    textLight: '374151'
  },
  'berry-cream': {
    name: 'Kem quả mọng',
    primary: '6D2E46',
    secondary: 'A26769',
    accent: 'ECE2D0',
    bgLight: 'FDFBF7',
    text: '3D3D3D',
    textLight: '6B7280'
  },
  'sage-calm': {
    name: 'Xô thơm tĩnh lặng',
    primary: '84B59F',
    secondary: '69A297',
    accent: '50808E',
    bgLight: 'F5F9F8',
    text: '3D4F4E',
    textLight: '6B7280'
  },
  'cherry-bold': {
    name: 'Anh đào táo bạo',
    primary: '990011',
    secondary: 'FCF6F5',
    accent: '2F3C7E',
    bgLight: 'FFFFFF',
    text: '1F2937',
    textLight: '6B7280'
  }
};

// Cấu trúc nội dung mặc định
const DEFAULT_OUTLINE = [
  { type: 'cover', title: 'Trang bìa', subtitle: 'Chủ đề trình bày' },
  { type: 'toc', title: 'Mục lục' },
  { type: 'content', title: 'Tổng quan nội dung' },
  { type: 'content', title: 'Ý chính 1' },
  { type: 'content', title: 'Ý chính 2' },
  { type: 'content', title: 'Ý chính 3' },
  { type: 'content', title: 'Phân tích tình huống' },
  { type: 'content', title: 'Trình bày dữ liệu' },
  { type: 'summary', title: 'Tổng kết' },
  { type: 'end', title: 'Cảm ơn' }
];

class PPTGenerator {
  constructor(options = {}) {
    this.pptx = new PptxGenJS();
    this.options = {
      title: options.title || 'Bản trình bày',
      author: options.author || 'PPT Generator',
      company: options.company || '',
      subject: options.subject || '',
      palette: options.palette || 'midnight-executive',
      language: options.language || 'zh',
      width: 13.33,  // 16:9
      height: 7.5
    };
    
    this.colors = COLOR_PALETTES[this.options.palette] || COLOR_PALETTES['midnight-executive'];
    this.pptx.layout = 'LAYOUT_16x9';
  }

  /**
   * Thiết lập thuộc tính bản trình bày
   */
  setMetadata() {
    this.pptx.author = this.options.author;
    this.pptx.title = this.options.title;
    this.pptx.subject = this.options.subject;
    this.pptx.company = this.options.company;
  }

  /**
   * Thêm trang bìa
   */
  addCoverPage(title, subtitle) {
    const slide = this.pptx.addSlide();
    
    // Nền tối
    slide.background = { color: this.colors.primary };
    
    // Phần tử trang trí - Hình tròn góc trên bên phải
    slide.addShape('ellipse', {
      x: 9, y: -1.5, w: 5, h: 5,
      fill: { color: this.colors.accent, transparency: 90 }
    });
    
    // Phần tử trang trí - Hình tròn góc dưới bên trái
    slide.addShape('ellipse', {
      x: -1, y: 5, w: 4, h: 4,
      fill: { color: this.colors.accent, transparency: 90 }
    });
    
    // Tiêu đề chính
    slide.addText(title, {
      x: 0.8, y: 2.5, w: 11.5, h: 1.5,
      fontSize: 48,
      fontFace: 'Microsoft YaHei',
      color: 'FFFFFF',
      bold: true,
      align: 'center'
    });
    
    // Tiêu đề phụ
    if (subtitle) {
      slide.addText(subtitle, {
        x: 0.8, y: 4.2, w: 11.5, h: 0.8,
        fontSize: 20,
        fontFace: 'Microsoft YaHei',
        color: this.colors.secondary,
        align: 'center'
      });
    }
    
    // Đường trang trí phía dưới
    slide.addShape('rectangle', {
      x: 5.5, y: 5.5, w: 2.5, h: 0.05,
      fill: { color: this.colors.accent }
    });
  }

  /**
   * Thêm trang mục lục
   */
  addTOCPage(items) {
    const slide = this.pptx.addSlide();
    slide.background = { color: this.colors.bgLight || 'FFFFFF' };
    
    // Tiêu đề trang
    slide.addText(this.options.language === 'zh' ? 'Mục lục' : 'Contents', {
      x: 0.8, y: 0.5, w: 11.5, h: 0.8,
      fontSize: 36,
      fontFace: 'Microsoft YaHei',
      color: this.colors.primary,
      bold: true
    });
    
    // Thanh trang trí bên trái
    slide.addShape('rectangle', {
      x: 0.8, y: 1.5, w: 0.1, h: 5.5,
      fill: { color: this.colors.primary }
    });
    
    // Các mục trong mục lục
    const startY = 1.8;
    const itemHeight = 0.9;
    
    items.forEach((item, index) => {
      // Số thứ tự
      slide.addText(String(index + 1).padStart(2, '0'), {
        x: 1.2, y: startY + index * itemHeight, w: 0.6, h: 0.6,
        fontSize: 24,
        fontFace: 'Microsoft YaHei',
        color: this.colors.primary,
        bold: true
      });
      
      // Tiêu đề
      slide.addText(item.title || item, {
        x: 2.0, y: startY + index * itemHeight, w: 9, h: 0.6,
        fontSize: 18,
        fontFace: 'Microsoft YaHei',
        color: this.colors.text || '333333'
      });
      
      // Đường phân cách
      if (index < items.length - 1) {
        slide.addShape('rectangle', {
          x: 2.0, y: startY + index * itemHeight + 0.7, w: 9, h: 0.01,
          fill: { color: 'E5E5E5' }
        });
      }
    });
  }

  /**
   * Thêm trang nội dung
   */
  addContentPage(title, content, layout = 'default') {
    const slide = this.pptx.addSlide();
    slide.background = { color: this.colors.bgLight || 'FFFFFF' };
    
    // Thanh trang trí phía trên
    slide.addShape('rectangle', {
      x: 0, y: 0, w: 13.33, h: 0.15,
      fill: { color: this.colors.primary }
    });
    
    // Tiêu đề trang
    slide.addText(title, {
      x: 0.8, y: 0.5, w: 11.5, h: 0.8,
      fontSize: 32,
      fontFace: 'Microsoft YaHei',
      color: this.colors.primary,
      bold: true
    });
    
    // Vùng nội dung
    if (typeof content === 'string') {
      // Nội dung văn bản thuần
      slide.addText(content, {
        x: 0.8, y: 1.6, w: 11.5, h: 5,
        fontSize: 16,
        fontFace: 'Microsoft YaHei',
        color: this.colors.text || '333333',
        valign: 'top',
        lineSpacingMultiple: 1.5
      });
    } else if (Array.isArray(content)) {
      // Nội dung danh sách
      const bulletItems = content.map(item => ({
        text: item,
        options: { bullet: true, breakLine: true }
      }));
      
      slide.addText(bulletItems, {
        x: 0.8, y: 1.6, w: 11.5, h: 5,
        fontSize: 16,
        fontFace: 'Microsoft YaHei',
        color: this.colors.text || '333333',
        valign: 'top',
        paraSpaceAfter: 12
      });
    }
  }

  /**
   * Thêm trang hiển thị số liệu lớn
   */
  addBigNumberPage(title, numbers) {
    const slide = this.pptx.addSlide();
    slide.background = { color: this.colors.bgLight || 'FFFFFF' };
    
    // Tiêu đề trang
    slide.addText(title, {
      x: 0.8, y: 0.5, w: 11.5, h: 0.8,
      fontSize: 32,
      fontFace: 'Microsoft YaHei',
      color: this.colors.primary,
      bold: true
    });
    
    // Thẻ dữ liệu
    const cardWidth = 3.5;
    const cardHeight = 2.5;
    const startX = 0.8;
    const startY = 2;
    const gap = 0.5;
    
    numbers.forEach((item, index) => {
      const x = startX + index * (cardWidth + gap);
      
      // Nền thẻ
      slide.addShape('roundRect', {
        x: x, y: startY, w: cardWidth, h: cardHeight,
        fill: { color: this.colors.primary },
        rectRadius: 0.1
      });
      
      // Số liệu
      slide.addText(item.value, {
        x: x, y: startY + 0.4, w: cardWidth, h: 1.2,
        fontSize: 48,
        fontFace: 'Microsoft YaHei',
        color: 'FFFFFF',
        bold: true,
        align: 'center'
      });
      
      // Nhãn
      slide.addText(item.label, {
        x: x, y: startY + 1.6, w: cardWidth, h: 0.6,
        fontSize: 14,
        fontFace: 'Microsoft YaHei',
        color: this.colors.secondary,
        align: 'center'
      });
    });
  }

  /**
   * Thêm trang tổng kết
   */
  addSummaryPage(title, points) {
    const slide = this.pptx.addSlide();
    slide.background = { color: this.colors.primary };
    
    // Tiêu đề trang
    slide.addText(title || (this.options.language === 'zh' ? 'Tổng kết' : 'Summary'), {
      x: 0.8, y: 0.5, w: 11.5, h: 1,
      fontSize: 36,
      fontFace: 'Microsoft YaHei',
      color: 'FFFFFF',
      bold: true
    });
    
    // Các ý chính
    const startY = 1.8;
    const itemHeight = 1;
    
    points.forEach((point, index) => {
      // Chấm tròn số thứ tự
      slide.addShape('ellipse', {
        x: 0.8, y: startY + index * itemHeight + 0.15, w: 0.35, h: 0.35,
        fill: { color: this.colors.accent }
      });
      
      // Số thứ tự
      slide.addText(String(index + 1), {
        x: 0.8, y: startY + index * itemHeight + 0.1, w: 0.35, h: 0.35,
        fontSize: 14,
        fontFace: 'Microsoft YaHei',
        color: this.colors.primary,
        bold: true,
        align: 'center',
        valign: 'middle'
      });
      
      // Văn bản
      slide.addText(point, {
        x: 1.4, y: startY + index * itemHeight, w: 10.5, h: 0.7,
        fontSize: 18,
        fontFace: 'Microsoft YaHei',
        color: 'FFFFFF'
      });
    });
  }

  /**
   * Thêm trang kết thúc
   */
  addEndPage(message) {
    const slide = this.pptx.addSlide();
    slide.background = { color: this.colors.primary };
    
    // Hình tròn trang trí
    slide.addShape('ellipse', {
      x: 4, y: 1.5, w: 5, h: 5,
      fill: { color: this.colors.accent, transparency: 92 }
    });
    
    // Lời kết
    slide.addText(message || (this.options.language === 'zh' ? 'Cảm ơn đã theo dõi' : 'Thank You'), {
      x: 0, y: 3, w: 13.33, h: 1.5,
      fontSize: 48,
      fontFace: 'Microsoft YaHei',
      color: 'FFFFFF',
      bold: true,
      align: 'center'
    });
  }

  /**
   * Tạo tất cả các trang dựa trên dàn ý
   */
  generateFromOutline(outline, contentData) {
    this.setMetadata();
    
    outline.forEach((page, index) => {
      switch (page.type) {
        case 'cover':
          this.addCoverPage(
            contentData.title || this.options.title,
            contentData.subtitle || ''
          );
          break;
          
        case 'toc':
          this.addTOCPage(contentData.toc || []);
          break;
          
        case 'content':
          this.addContentPage(
            page.title,
            contentData[`content${index}`] || []
          );
          break;
          
        case 'big-number':
          this.addBigNumberPage(
            page.title,
            contentData[`numbers${index}`] || []
          );
          break;
          
        case 'summary':
          this.addSummaryPage(
            page.title,
            contentData.summary || []
          );
          break;
          
        case 'end':
          this.addEndPage(contentData.endMessage || '');
          break;
      }
    });
  }

  /**
   * Lưu tệp
   */
  async save(outputPath) {
    try {
      await this.pptx.writeFile({ fileName: outputPath });
      console.log(`✅ Đã tạo PPT: ${outputPath}`);
      return outputPath;
    } catch (error) {
      console.error('❌ Tạo thất bại:', error);
      throw error;
    }
  }
}

// Sử dụng qua CLI
if (require.main === module) {
  const args = process.argv.slice(2);
  
  const options = {
    title: 'Bản trình bày',
    palette: 'midnight-executive',
    language: 'zh',
    output: path.join(process.env.HOME, 'Desktop', 'Bản trình bày.pptx')
  };
  
  // Phân tích tham số
  for (let i = 0; i < args.length; i++) {
    if (args[i] === '--title' || args[i] === '-t') {
      options.title = args[++i];
    } else if (args[i] === '--palette' || args[i] === '-p') {
      options.palette = args[++i];
    } else if (args[i] === '--lang' || args[i] === '-l') {
      options.language = args[++i];
    } else if (args[i] === '--output' || args[i] === '-o') {
      options.output = args[++i];
    }
  }
  
  // Tạo PPT mẫu
  const generator = new PPTGenerator(options);
  
  generator.generateFromOutline(DEFAULT_OUTLINE, {
    title: options.title,
    subtitle: options.language === 'zh' ? 'Được tạo thông minh bởi AI' : 'Generated by AI',
    toc: [
      { title: 'Tổng quan nội dung' },
      { title: 'Phân tích ý chính' },
      { title: 'Nghiên cứu tình huống' },
      { title: 'Giải thích dữ liệu' },
      { title: 'Tổng kết và triển vọng' }
    ],
    content1: ['Đây là ý chính thứ nhất, trình bày chi tiết nội dung liên quan...'],
    content2: ['Đây là ý chính thứ hai, trình bày chi tiết nội dung liên quan...'],
    summary: [
      'Ý chính một: Kết luận quan trọng',
      'Ý chính hai: Nhận định cốt lõi',
      'Ý chính ba: Đề xuất khả thi'
    ]
  });
  
  generator.save(options.output).catch(console.error);
}

module.exports = PPTGenerator;
