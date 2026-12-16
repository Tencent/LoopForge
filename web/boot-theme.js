// Loaded synchronously from <head> (CSP forbids inline scripts) so the first paint already has the right theme.
// Read-only mirror of readThemePreference/resolvedTheme in app.js; app.js still migrates and clears the legacy key.
(function(){
  var theme='light';
  var navLayout='left';
  try{
    var valid=function(value){return value==='light'||value==='dark'||value==='system'};
    var preference=localStorage.getItem('agentflow.theme.v3');
    if(!valid(preference))preference=localStorage.getItem('agentflow.native-chat.theme');
    if(!valid(preference))preference=localStorage.getItem('loopforge.theme.v3');
    if(!valid(preference))preference='light';
    theme=preference==='system'?(matchMedia('(prefers-color-scheme: dark)').matches?'dark':'light'):preference;
    var savedLayout=localStorage.getItem('agentflow.navLayout.v1');
    if(savedLayout==='left'||savedLayout==='top')navLayout=savedLayout;
  }catch(e){theme='light';navLayout='left'}
  var effectiveLayout=(typeof matchMedia==='function'&&matchMedia('(max-width: 1000px)').matches)?'top':navLayout;
  document.documentElement.dataset.theme=theme;
  document.documentElement.dataset.navLayout=effectiveLayout;
})();
