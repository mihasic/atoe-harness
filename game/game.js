import {controls} from './controls.js'
import * as T from './three.module.js'
const g = await (await fetch('settings.json')).json()
const scene = new T.Scene(), camera = new T.PerspectiveCamera(60,1,.1,95)
scene.background = new T.Color(g.Sky)
scene.fog = new T.Fog(g.Sky, 14, 70)
const renderer = new T.WebGLRenderer({powerPreference:'low-power'})
document.body.append(renderer.domElement)
function resize(){
  camera.aspect = innerWidth/innerHeight
  camera.updateProjectionMatrix()
  renderer.setPixelRatio(Math.min(1,1280/innerWidth))
  renderer.setSize(innerWidth,innerHeight)
  renderer.render(scene,camera)
}
resize()
addEventListener('resize',resize)
camera.position.set(0,6,9)
camera.lookAt(0,0,-6)
scene.add(new T.HemisphereLight(0xffffff,0x7874fc,1.8))
const sun = new T.DirectionalLight(0xffe6d3,2)
sun.position.set(4,8,2)
scene.add(sun)
function mesh(geometry,color){
  const m = new T.Mesh(geometry,new T.MeshLambertMaterial({color}))
  scene.add(m)
  return m
}
const road = mesh(new T.BoxGeometry(g.Lanes*2,.2,90),0x302a58)
road.position.set(0,-.12,-36)
for(let i=0;i<=g.Lanes;i++){
  const line=mesh(new T.BoxGeometry(.045,.03,90),i===0||i===g.Lanes?g.Player:0x7365ba)
  line.position.set(i*2-g.Lanes,0,-36)
}
const player=mesh(g.Shape==='ball'?new T.SphereGeometry(.65,16,12):
  g.Shape==='ship'?new T.ConeGeometry(.8,2,4):new T.BoxGeometry(1.2,1.2,1.2),g.Player)
if(g.Shape==='ship') player.rotation.x=-Math.PI/2
player.position.y=.7
const rocks=Array.from({length:Math.ceil(72/g.Spacing)},()=>mesh(new T.OctahedronGeometry(.95),g.Obstacle))
const panel=document.querySelector('section'), counter=document.querySelector('strong')
let lane,score,playing=false,last=0
function place(m,z){
  m.position.set(2*Math.floor(Math.random()*g.Lanes)-g.Lanes+1,1,z)
}
function reset(){
  lane=Math.floor(g.Lanes/2)
  player.position.x=lane*2-g.Lanes+1
  counter.textContent=score=0
  rocks.forEach((m,i)=>place(m,-13-i*g.Spacing))
}
reset()
const pad=document.querySelector('nav')
const held=controls(action=>{
  if(!playing){
    if(action!=='start') return
    reset()
    panel.hidden=playing=true
    pad.hidden=false
    last=performance.now()
    requestAnimationFrame(frame)
    return
  }
  if(action==='left') lane=Math.max(0,lane-1)
  if(action==='right') lane=Math.min(g.Lanes-1,lane+1)
})
function frame(now){
  const dt=Math.min(.05,(now-last)/1000)
  last=now
  if(playing){
    player.position.x+=(lane*2-g.Lanes+1-player.position.x)*Math.min(1,dt*16)
    camera.position.x=player.position.x*.65
    const speed=g.Speed*(1+0.4*(Number(held('up'))-Number(held('down'))))
    for(const m of rocks){
      m.rotation.y+=dt*2
      m.position.z+=dt*speed
      if(Math.abs(m.position.z)<1.15&&Math.abs(m.position.x-player.position.x)<1.15){
        panel.hidden=playing=false
        pad.hidden=true
        panel.querySelector('button').textContent='▶ Play again'
        panel.querySelector('h1').textContent=score+' passed!'
        break
      }
      if(m.position.z>2){
        place(m,m.position.z-rocks.length*g.Spacing)
        counter.textContent=++score
      }
    }
  }
  renderer.render(scene,camera)
  if(playing) requestAnimationFrame(frame)
}
requestAnimationFrame(frame)
