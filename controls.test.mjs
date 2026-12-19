import test from 'node:test'
import assert from 'node:assert/strict'
import {controls} from './game/controls.js'
test('keys, touch and trackpad gestures share actions',()=>{
  const target=new EventTarget(),button=new EventTarget(),log=[]
  button.dataset={action:'up'}
  button.setPointerCapture=()=>{}
  const held=controls(a=>log.push(a),target,[button])
  function emit(to,name,props){to.dispatchEvent(Object.assign(new Event(name),props))}
  for(const code of ['ArrowLeft','KeyA','ArrowRight','KeyD','ArrowUp','KeyW','ArrowDown','KeyS','Enter','Space']){
    emit(target,'keydown',{code})
    emit(target,'keydown',{code,repeat:true})
    emit(target,'keyup',{code})
  }
  emit(button,'pointerdown',{button:0,pointerId:1})
  assert(held('up'))
  emit(button,'pointercancel',{pointerId:1})
  assert(!held('up'))
  for(let i=0;i<6;i++)emit(target,'wheel',{deltaX:-20,deltaY:0,deltaMode:0})
  assert.deepEqual(log,['left','left','right','right','up','up','down','down','start','start','up','left'])
})
