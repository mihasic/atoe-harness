// One action vocabulary for physical keys (including non-Latin layouts),
// touch, and trackpads. A fresh press fires once, even when held down.
export const bindings = {
  ArrowLeft:'left', KeyA:'left', ArrowRight:'right', KeyD:'right',
  ArrowUp:'up', KeyW:'up', ArrowDown:'down', KeyS:'down',
  Enter:'start', Space:'start'
}

export function controls(press, target=window, buttons=document.querySelectorAll('[data-action]')){
  const held=new Map()
  function down(source, action){
    if(held.has(source)) return
    held.set(source,action)
    press(action)
  }
  target.addEventListener('keydown',e=>{
    if(!Object.hasOwn(bindings,e.code)||e.altKey||e.ctrlKey||e.metaKey||e.isComposing) return
    e.preventDefault()
    if(!e.repeat) down(e.code,bindings[e.code])
  })
  target.addEventListener('keyup',e=>held.delete(e.code))
  target.addEventListener('blur',()=>held.clear())
  for(const button of buttons){
    button.addEventListener('pointerdown',e=>{
      if(e.button!==0) return
      button.setPointerCapture(e.pointerId)
      down(e.pointerId,button.dataset.action)
    })
    for(const event of ['pointerup','pointercancel','lostpointercapture']){
      button.addEventListener(event,e=>held.delete(e.pointerId))
    }
    button.addEventListener('click',e=>{
      if(e.detail===0) press(button.dataset.action)
    })
  }
  // Treat momentum events as part of the same two-finger gesture.
  let last=-Infinity,total=0,sent=false
  target.addEventListener('wheel',e=>{
    if(e.ctrlKey||Math.abs(e.deltaY)>=Math.abs(e.deltaX)) return
    e.preventDefault()
    if(e.timeStamp-last>160){total=0;sent=false}
    last=e.timeStamp
    total+=e.deltaX*(e.deltaMode===0?1:16)
    if(!sent&&Math.abs(total)>=32){
      sent=true
      press(total<0?'left':'right')
    }
  },{passive:false})
  return action=>[...held.values()].includes(action)
}
