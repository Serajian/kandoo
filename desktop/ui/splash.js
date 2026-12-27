// The comb that turns once and fills with honey when the window opens.
const DUR = 2.4;

export async function splash(brand){
  if(matchMedia('(prefers-reduced-motion: reduce)').matches || document.hidden) return;
  const el = document.createElement('div');
  el.className = 'splash'; el.setAttribute('aria-hidden', 'true');
  el.innerHTML = '<canvas></canvas><b></b>';
  const cv = el.firstChild, word = el.lastChild;
  word.textContent = brand;
  document.body.append(el);
  let over = false, renderer;
  const end = () => { if(over) return; over = true; el.classList.add('off'); setTimeout(() => { el.remove(); renderer?.dispose(); renderer?.forceContextLoss(); }, 400); };
  el.addEventListener('click', end);
  addEventListener('keydown', end, {once:true});
  try {
    await new Promise((ok, no) => { const s = document.createElement('script'); s.src = 'vendor/three.min.js'; s.onload = ok; s.onerror = no; document.head.append(s); });
    renderer = new THREE.WebGLRenderer({canvas:cv, antialias:true, alpha:true});
  } catch { return end(); } // without 3D the window just opens
  renderer.setPixelRatio(Math.min(devicePixelRatio || 1, 2));
  renderer.outputEncoding = THREE.sRGBEncoding;
  renderer.toneMapping = THREE.ACESFilmicToneMapping; renderer.toneMappingExposure = 0.92;

  const scene = new THREE.Scene();
  const cam = new THREE.PerspectiveCamera(30, 1, 0.1, 100);
  cam.position.set(0, 0, 13);

  scene.add(new THREE.HemisphereLight(0xffeccc, 0x1a1208, 0.14));
  const key = new THREE.DirectionalLight(0xfff0d2, 0.95); key.position.set(5, 7, 7); scene.add(key);
  const fillL = new THREE.DirectionalLight(0x9fb8e8, 0.14); fillL.position.set(-7, 2, 4); scene.add(fillL);
  const rim = new THREE.DirectionalLight(0xff9c20, 0.5); rim.position.set(-5, -4, -7); scene.add(rim);
  const face = new THREE.DirectionalLight(0xffe7bd, 0.16); face.position.set(1.5, 2.5, 9); scene.add(face);

  /* The comb is one dark plate with a hexagonal hole per cell, cut to a clean hexagon,
     plus a honey plug in every hole that grows from the back wall forward. */
  const N = 4, S3 = Math.sqrt(3), uCR = 1;
  function pointyNorm(x, y){ return Math.max(Math.abs(x), Math.abs(.5*x + .8660254*y), Math.abs(.5*x - .8660254*y)); }
  function hexPts(cx, cy, s, flat){
    const o = [];
    for(let i = 0; i < 6; i++){
      const a = Math.PI / 180 * (60 * i + (flat ? 0 : -90));
      o.push([cx + s * Math.cos(a), cy + s * Math.sin(a)]);
    }
    return o;
  }
  /* clip a polygon against the six half planes of the outer hexagon */
  function clipHex(poly, R){
    let out = poly;
    for(let i = 0; i < 6 && out.length; i++){
      const th = Math.PI / 180 * (60 * i), nx = Math.cos(th), ny = Math.sin(th), d = R * 0.8660254;
      const inp = out; out = [];
      for(let j = 0; j < inp.length; j++){
        const A = inp[j], B = inp[(j + 1) % inp.length];
        const da = A[0] * nx + A[1] * ny - d, db = B[0] * nx + B[1] * ny - d;
        if(da <= 0) out.push(A);
        if((da < 0 && db > 0) || (da > 0 && db < 0)){
          const t = da / (da - db);
          out.push([A[0] + (B[0] - A[0]) * t, A[1] + (B[1] - A[1]) * t]);
        }
      }
    }
    return out;
  }
  function shapeOf(pts){
    const sh = new THREE.Shape();
    pts.forEach(function(p, i){ i ? sh.lineTo(p[0], p[1]) : sh.moveTo(p[0], p[1]); });
    sh.closePath(); return sh;
  }
  function pathOf(pts){
    const ph = new THREE.Path();
    pts.forEach(function(p, i){ i ? ph.lineTo(p[0], p[1]) : ph.moveTo(p[0], p[1]); });
    ph.closePath(); return ph;
  }

  const centres = [];
  for(let q = -N; q <= N; q++) for(let r = -N; r <= N; r++){
    if(Math.abs(q) + Math.abs(r) + Math.abs(q + r) > 2 * N) continue;
    centres.push([1.5 * q, S3 * (r + q / 2)]);
  }
  let A = 0;
  centres.forEach(function(c){ A = Math.max(A, pointyNorm(c[0], c[1])); });
  const Runit = (A + 0.37) / 0.8660254;      // outer hexagon, same cut as the flat mark
  const K = 3.0 / Runit;                      // scale so the mark fits the frame
  const R = Runit * K, CR = K, DEPTH = 0.62;

  const holes = [], plugs = [];
  centres.forEach(function(c){
    const cx = c[0] * K, cy = c[1] * K;
    const p = clipHex(hexPts(cx, cy, CR * 0.86, true), R);
    if(p.length > 2){ holes.push(p); plugs.push(p); }
  });

  const plateShape = shapeOf(hexPts(0, 0, R, false));
  plateShape.holes = holes.map(pathOf);
  const plateGeo = new THREE.ExtrudeGeometry(plateShape, {depth:DEPTH, bevelEnabled:true,
    bevelThickness:0.015, bevelSize:0.015, bevelSegments:1});
  plateGeo.translate(0, 0, -DEPTH / 2);

  const backGeo = new THREE.ExtrudeGeometry(shapeOf(hexPts(0, 0, R, false)),
    {depth:0.1, bevelEnabled:false});
  backGeo.translate(0, 0, -DEPTH / 2 - 0.1);

  const wallMat = new THREE.MeshStandardMaterial({color:0x100D0A, roughness:0.9, metalness:0.03});
  const backMat = new THREE.MeshStandardMaterial({color:0x070604, roughness:0.96, metalness:0});
  const HoneyCtor = THREE.MeshPhysicalMaterial || THREE.MeshStandardMaterial;
  const honeyMat = new HoneyCtor({color:0xB46206, roughness:0.33, metalness:0.04,
    clearcoat:0.85, clearcoatRoughness:0.4, emissive:0x160C01, emissiveIntensity:0.26});

  const comb = new THREE.Group(), cells = [];
  comb.add(new THREE.Mesh(plateGeo, wallMat));
  comb.add(new THREE.Mesh(backGeo, backMat));
  plugs.forEach(function(p){
    const g = new THREE.ExtrudeGeometry(shapeOf(p), {depth:DEPTH * 0.86, bevelEnabled:true,
      bevelThickness:0.012, bevelSize:0.012, bevelSegments:1});
    const m = new THREE.Mesh(g, honeyMat);
    m.position.z = -DEPTH / 2;            // z = 0 is the back wall; it grows forward
    m.scale.z = 0.001; comb.add(m);
    let cx = 0, cy = 0;
    p.forEach(function(v){ cx += v[0]; cy += v[1]; });
    cx /= p.length; cy /= p.length;
    const jit = Math.abs(Math.sin(cx * 12.9898 + cy * 78.233) * 43758.5453) % 1;
    cells.push({m:m, d:((cy + R) / (2 * R)) * 0.74 + jit * 0.06});
  });
  comb.rotation.x = -0.22;
  scene.add(comb);

  const smooth = function(x){ return x * x * (3 - 2 * x); };
  const outBack = function(x){ const c = 1.7; return 1 + (c + 1) * Math.pow(x - 1, 3) + c * Math.pow(x - 1, 2); };

  function apply(p){
    const e = smooth(p), s = 0.62 + 0.38 * outBack(Math.min(1, p / 0.8));
    comb.rotation.set(-0.34 + 0.2 * e, (1 - e) * -Math.PI * 2, (1 - e) * 0.1);
    comb.scale.set(s, s, s);
    comb.position.y = (1 - e) * 0.3;
    cells.forEach(c => {
      const f = Math.min(1, Math.max(0, (p - c.d) / 0.2));
      c.m.scale.z = Math.max(0.0015, outBack(f) * 0.995 + 0.005);
      c.m.visible = f > 0;
    });
    word.classList.toggle('on', p > 0.86);
  }
  renderer.setSize(cv.clientWidth, cv.clientWidth, false);
  const t0 = performance.now();
  requestAnimationFrame(function frame(now){
    if(over) return;
    const p = Math.min(1, Math.max(0, now - t0) / (DUR * 1000));
    apply(p); renderer.render(scene, cam);
    if(p < 1) requestAnimationFrame(frame); else setTimeout(end, 350);
  });
}
