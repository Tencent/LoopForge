/**
 * Mermaid 图表渲染：把 renderMarkdown({ diagrams: true }) 生成的
 * `.artifact-mermaid` 占位符替换成经 DOMPurify 清洗的 SVG 图片。
 * 交付物预览弹窗与需求概览页共用同一份实现；同一份源码（含主题）只绘制一次。
 */
let diagramCounter=0;
const diagramSvgCache=new Map();
const DIAGRAM_CACHE_LIMIT=64;

function diagramLabel(zh,en){
  return typeof lfT==='function'?lfT(zh,en):zh;
}

function loadDiagramRenderer(){
  return import('/chatbot/render-diagram.js');
}

function diagramIntrinsicSize(svg){
  const node=new DOMParser().parseFromString(svg,'image/svg+xml').documentElement;
  const box=node?.viewBox?.baseVal;
  if(box?.width>0&&box?.height>0)return {width:box.width,height:box.height};
  const parts=node?.getAttribute?.('viewBox')?.trim().split(/[\s,]+/).map(Number);
  return parts&&parts.length===4&&parts[2]>0&&parts[3]>0?{width:parts[2],height:parts[3]}:null;
}

function rememberDiagramSvg(key,svg){
  if(diagramSvgCache.size>=DIAGRAM_CACHE_LIMIT)diagramSvgCache.clear();
  diagramSvgCache.set(key,svg);
}

async function drawDiagramFigure(figure,loadRenderer){
  const source=figure.querySelector('code')?.textContent||'';
  const theme=document.documentElement.dataset.theme==='dark'?'dark':'neutral';
  const cacheKey=theme+'\n'+source;
  const heading=figure.previousElementSibling;
  const title=heading?.matches('h1,h2,h3,h4,h5,h6')?heading.textContent:diagramLabel('架构图','Diagram');
  try{
    let svg=diagramSvgCache.get(cacheKey);
    if(!svg){
      const loader=typeof loadRenderer==='function'?loadRenderer:loadDiagramRenderer;
      const {renderDiagram}=await loader();
      if(!figure.isConnected)return;
      svg=await renderDiagram('mermaid-diagram-'+(++diagramCounter),source);
      rememberDiagramSvg(cacheKey,svg);
    }
    if(!figure.isConnected)return;
    const img=new Image();
    img.alt=title;
    img.src='data:image/svg+xml;charset=utf-8,'+encodeURIComponent(svg);
    // 图片解码失败不该丢掉已经清洗过的 SVG，data URI 仍能正常显示。
    if(typeof img.decode==='function'){try{await img.decode()}catch{}}
    if(!figure.isConnected)return;
    const size=diagramIntrinsicSize(svg);
    if(size){
      img.width=Math.ceil(size.width);
      img.height=Math.ceil(size.height);
      img.style.minWidth=Math.ceil(size.width*0.85)+'px';
    }
    figure.replaceChildren(img);
  }catch{
    if(!figure.isConnected)return;
    const status=figure.querySelector('span[role="status"]')||figure.querySelector('span');
    if(status)status.textContent=diagramLabel('图表未能渲染，请检查图表定义。','Could not render diagram. Please check the diagram syntax.');
    const pre=figure.querySelector('pre');
    if(pre)pre.hidden=false;
  }
}

/** 绘制 root 下所有尚未渲染的图表；没有占位符时立即返回。 */
async function hydrateDiagramFigures(root,loadRenderer){
  if(!root)return;
  const figures=Array.from(root.querySelectorAll('.artifact-mermaid'));
  if(!figures.length)return;
  await Promise.all(figures.map(figure=>drawDiagramFigure(figure,loadRenderer)));
}
