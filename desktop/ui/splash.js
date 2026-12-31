// The comb that lights its own edge, shoots light to its middle and fills with honey when the window opens, on the phone too.
// The picture is design/splash.html: everything inside build() is taken from there, number for number.
export const DUR = 5;
const REST = 1.1; // seconds: the film, then its name glows and the last picture stays a moment
const MORE = 4; // seconds the last picture stays at most while Kandoo still fetches what is new

/* the whole scene; show(p) draws one frame, p from 0 to 1 */
export function build(THREE, cv, stage){
  const renderer = new THREE.WebGLRenderer({canvas:cv, antialias:true});
  renderer.setPixelRatio(Math.min(devicePixelRatio || 1, 1.5));
  renderer.toneMapping = THREE.ACESFilmicToneMapping;
  renderer.toneMappingExposure = 0.96;
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.type = THREE.PCFSoftShadowMap;
  THREE.RectAreaLightUniformsLib.init();

  const scene = new THREE.Scene();
  const cam = new THREE.PerspectiveCamera(42, 1, 0.1, 70);

  /* ---- the studio, baked from emissive panels into an environment map ---- */
  function studio(){
    const s = new THREE.Scene();
    s.background = new THREE.Color(0x07070A);
    const panel = (w, h, hex, power, pos) => {
      const m = new THREE.Mesh(new THREE.PlaneGeometry(w, h),
        new THREE.MeshBasicMaterial({color:new THREE.Color(hex).multiplyScalar(power), side:THREE.DoubleSide}));
      m.position.set(pos[0], pos[1], pos[2]); m.lookAt(0, 0, 0); s.add(m);
    };
    panel(5, 16, 0xFFF3E2, 4.4, [13, 5, 9]);       /* key softbox, narrow and tall, right */
    panel(2.4, 20, 0xDCE7FF, 3.0, [-13, 2, 6]);    /* cool strip, left */
    panel(12, 7, 0xFF9A2A, 2.2, [-7, 5, -13]);     /* warm back light */
    panel(20, 14, 0xFFFFFF, 0.9, [0, 15, -1]);     /* soft ceiling */
    panel(34, 34, 0x08080A, 1.0, [0, -10, 0]);     /* dark floor, nothing lights from below */
    return s;
  }
  const pmrem = new THREE.PMREMGenerator(renderer);
  scene.environment = pmrem.fromScene(studio(), 0.018).texture;
  scene.background = new THREE.Color(0x0A0A0C);
  scene.fog = new THREE.Fog(0x36343A, 15, 27);     /* fades the far floor into the backdrop only */

  const MY = 1.15;                                  /* how high the mark stands */
  const key = new THREE.RectAreaLight(0xfff2de, 15, 3.6, 10);
  key.position.set(8.5, 3.6, 7.2); key.lookAt(0, MY, 0); scene.add(key);
  const fill = new THREE.RectAreaLight(0xc2d6ff, 7, 3, 9);
  fill.position.set(-8.5, 0.6, 6.5); fill.lookAt(0, MY, 0); scene.add(fill);
  const rim = new THREE.RectAreaLight(0xffa233, 7, 3.2, 5);
  rim.position.set(-4.2, 4.6, -5.5); rim.lookAt(0, MY, 0); scene.add(rim);
  const sun = new THREE.DirectionalLight(0xfff0dc, 1.15);
  sun.position.set(2.2, 7.5, 8.5); sun.castShadow = true;
  sun.shadow.mapSize.set(2048, 2048);
  sun.shadow.camera.near = 1; sun.shadow.camera.far = 20;
  sun.shadow.camera.left = -7; sun.shadow.camera.right = 7;
  sun.shadow.camera.top = 7; sun.shadow.camera.bottom = -7;
  sun.shadow.bias = -0.0006; sun.shadow.normalBias = 0.02; sun.shadow.radius = 9;
  scene.add(sun);

  const floor = new THREE.Mesh(new THREE.PlaneGeometry(80, 80),
    new THREE.MeshStandardMaterial({color:0x17171C, roughness:0.62, metalness:0.1, envMapIntensity:0.5}));
  floor.rotation.x = -Math.PI / 2;
  floor.position.y = -2.04;                         /* exactly where the lower tip lands */
  floor.receiveShadow = true;
  scene.add(floor);

  function shadowTexture(){
    const c = document.createElement('canvas'); c.width = c.height = 256;
    const g = c.getContext('2d');
    const rad = g.createRadialGradient(128, 128, 0, 128, 128, 128);
    rad.addColorStop(0, 'rgba(0,0,0,0.9)'); rad.addColorStop(0.35, 'rgba(0,0,0,0.45)');
    rad.addColorStop(0.7, 'rgba(0,0,0,0.12)'); rad.addColorStop(1, 'rgba(0,0,0,0)');
    g.fillStyle = rad; g.fillRect(0, 0, 256, 256);
    const t = new THREE.CanvasTexture(c); t.colorSpace = THREE.SRGBColorSpace; return t;
  }
  const contact = new THREE.Mesh(new THREE.PlaneGeometry(1, 1),
    new THREE.MeshBasicMaterial({map:shadowTexture(), transparent:true, depthWrite:false, fog:false}));
  contact.rotation.x = -Math.PI / 2;
  contact.position.set(0, -2.034, 0.2);
  contact.scale.set(5.6, 2.6, 1);
  contact.renderOrder = 2;
  scene.add(contact);

  const cyc = new THREE.Mesh(new THREE.SphereGeometry(34, 32, 24),
    new THREE.ShaderMaterial({side:THREE.BackSide, depthWrite:false, fog:false,
      vertexShader:'varying vec3 vP; void main(){ vP = position; gl_Position = projectionMatrix * modelViewMatrix * vec4(position,1.0); }',
      fragmentShader:'varying vec3 vP; void main(){ float h = clamp(vP.y / 34.0 * 0.5 + 0.5, 0.0, 1.0);' +
        ' vec3 c = mix(vec3(0.016,0.016,0.020), vec3(0.085,0.082,0.090), pow(h, 1.5));' +
        ' gl_FragColor = vec4(c, 1.0); }'}));
  scene.add(cyc);

  /* ---- the mark ---- */
  const S3 = Math.sqrt(3), N = 4;                   /* N = rings of cells; 4 gives 61 cells */
  const cellsRaw = [];
  for(let q = -N; q <= N; q++) for(let r = -N; r <= N; r++){
    if(Math.abs(q) + Math.abs(r) + Math.abs(q + r) > 2 * N) continue;
    cellsRaw.push([1.5 * q, S3 * (r + q / 2)]);
  }
  const K = 3.0 / (1.5 * N + 1), CELL = K;
  const pts = cellsRaw.map(c => [c[0] * K, c[1] * K]);
  const pointyNorm = (x, y) => Math.max(Math.abs(x), Math.abs(.5*x + .8660254*y), Math.abs(.5*x - .8660254*y));
  let A0 = 0; pts.forEach(p => { A0 = Math.max(A0, pointyNorm(p[0], p[1])); });
  const R = (A0 + CELL * .37) / .8660254;           /* outer radius of the plate */
  const DEPTH = 0.78;

  const hexPts = (cx, cy, s, flat) => {
    const o = [];
    for(let i = 0; i < 6; i++){
      const a = Math.PI / 180 * (60 * i + (flat ? 0 : -90));
      o.push([cx + s * Math.cos(a), cy + s * Math.sin(a)]);
    }
    return o;
  };
  const clipHex = (poly, rad) => {                  /* Sutherland-Hodgman against a hexagon */
    let out = poly;
    for(let i = 0; i < 6 && out.length; i++){
      const th = Math.PI / 180 * (60 * i), nx = Math.cos(th), ny = Math.sin(th), d = rad * 0.8660254;
      const inp = out; out = [];
      for(let j = 0; j < inp.length; j++){
        const A = inp[j], B = inp[(j + 1) % inp.length];
        const da = A[0]*nx + A[1]*ny - d, db = B[0]*nx + B[1]*ny - d;
        if(da <= 0) out.push(A);
        if((da < 0 && db > 0) || (da > 0 && db < 0)){
          const t = da / (da - db);
          out.push([A[0] + (B[0]-A[0])*t, A[1] + (B[1]-A[1])*t]);
        }
      }
    }
    return out;
  };
  const shapeOf = p => { const s = new THREE.Shape(); p.forEach((q, i) => i ? s.lineTo(q[0], q[1]) : s.moveTo(q[0], q[1])); s.closePath(); return s; };
  const pathOf = p => { const s = new THREE.Path(); p.forEach((q, i) => i ? s.lineTo(q[0], q[1]) : s.moveTo(q[0], q[1])); s.closePath(); return s; };

  const RIM = CELL * 0.35;                          /* solid border band round the outline */
  const holes = [];
  pts.forEach(p => { const c = clipHex(hexPts(p[0], p[1], CELL * 0.86, true), R - RIM); if(c.length > 2) holes.push({poly:c, mid:p}); });

  const plateShape = shapeOf(hexPts(0, 0, R, false));
  plateShape.holes = holes.map(h => pathOf(h.poly));
  const plateGeo = new THREE.ExtrudeGeometry(plateShape, {depth:DEPTH, bevelEnabled:true,
    bevelThickness:0.018, bevelSize:0.018, bevelSegments:2, curveSegments:1});
  plateGeo.translate(0, 0, -DEPTH / 2);
  const backGeo = new THREE.ExtrudeGeometry(shapeOf(hexPts(0, 0, R, false)), {depth:0.12, bevelEnabled:false});
  backGeo.translate(0, 0, -DEPTH / 2 - 0.12);

  const frameMat = new THREE.MeshPhysicalMaterial({color:0x0D0C11, roughness:0.55, metalness:0.5,
    clearcoat:0.2, clearcoatRoughness:0.5, envMapIntensity:0.45});
  const backMat = new THREE.MeshStandardMaterial({color:0x08070A, roughness:0.92, metalness:0.1, envMapIntensity:0.3});

  /* all the honey in one mesh; each cell carries its own centre and its own small differences,
     because identical surfaces would catch the light identically */
  const honeyGeos = holes.map(h => {
    const g = new THREE.ExtrudeGeometry(shapeOf(h.poly), {depth:DEPTH * 0.9, bevelEnabled:true,
      bevelThickness:0.03, bevelSize:0.03, bevelSegments:3, curveSegments:1});
    g.translate(0, 0, -DEPTH / 2 + DEPTH * 0.05);
    const hash = (a, b) => { const v = Math.sin(a * 127.1 + b * 311.7) * 43758.5453; return v - Math.floor(v); };
    const r1 = hash(h.mid[0], h.mid[1]), r2 = hash(h.mid[1] + 3.3, h.mid[0] - 1.7), r3 = hash(h.mid[0] * 2.1 + 5, h.mid[1] * 1.3);
    const tx = (r1 - 0.5) * 0.42, ty = (r2 - 0.5) * 0.42, dome = 1.05 + (r3 - 0.5) * 0.8, rgh = 0.72 + r2 * 0.8;
    const n = g.attributes.position.count, a = new Float32Array(n * 2), v = new Float32Array(n * 4);
    for(let i = 0; i < n; i++){
      a[i * 2] = h.mid[0]; a[i * 2 + 1] = h.mid[1];
      v[i * 4] = tx; v[i * 4 + 1] = ty; v[i * 4 + 2] = dome; v[i * 4 + 3] = rgh;
    }
    g.setAttribute('aCell', new THREE.BufferAttribute(a, 2));
    g.setAttribute('aVar', new THREE.BufferAttribute(v, 4));
    return g;
  });
  const honeyGeo = THREE.mergeGeometries(honeyGeos, false);

  const honeyMat = new THREE.MeshPhysicalMaterial({
    color:0xF0A52E, roughness:0.115, metalness:0,
    transmission:0.58, thickness:1.05, ior:1.46,
    clearcoat:0.7, clearcoatRoughness:0.07,
    attenuationColor:new THREE.Color(0xBE7208), attenuationDistance:2.4,
    emissive:new THREE.Color(0x3A1D02), emissiveIntensity:1,
    envMapIntensity:1.3
  });
  const uRadius = {value:0}, uCenter = {value:new THREE.Vector2(0, 0)},
        uSweep = {value:-99}, uDome = {value:1}, uWake = {value:0};
  honeyMat.onBeforeCompile = sh => {
    sh.uniforms.uRadius = uRadius; sh.uniforms.uCenter = uCenter; sh.uniforms.uSweep = uSweep;
    sh.uniforms.uDome = uDome; sh.uniforms.uWake = uWake;
    sh.vertexShader = 'attribute vec2 aCell;\nattribute vec4 aVar;\nvarying vec4 vVar;\nvarying vec2 vCell;\nvarying vec3 vNx;\nvarying vec3 vNy;\nvarying float vNz;\nvarying vec3 vLocalPos;\n' +
      sh.vertexShader.replace('#include <begin_vertex>',
        '#include <begin_vertex>\n vLocalPos = transformed;\n vCell = aCell;\n vVar = aVar;\n vNz = normal.z;\n vNx = normalMatrix * vec3(1.0, 0.0, 0.0);\n vNy = normalMatrix * vec3(0.0, 1.0, 0.0);');
    sh.fragmentShader = 'uniform float uRadius;\nuniform float uSweep;\nuniform float uDome;\nuniform float uWake;\nuniform vec2 uCenter;\nvarying vec3 vLocalPos;\nvarying vec2 vCell;\nvarying vec4 vVar;\nvarying vec3 vNx;\nvarying vec3 vNy;\nvarying float vNz;\n' +
      sh.fragmentShader
        .replace('#include <normal_fragment_begin>',
          '#include <normal_fragment_begin>\n if(vNz > 0.5){\n vec2 rel = vLocalPos.xy - vCell;\n vec3 nn = normal + (vNx * (rel.x * vVar.z + vVar.x) + vNy * (rel.y * vVar.z + vVar.y)) * 1.55 * uDome;\n float rip = sin((vLocalPos.x * 8.0) + vCell.y * 5.0) * cos((vLocalPos.y * 9.5) - vCell.x * 4.0);\n nn += (vNx * rip + vNy * rip * 0.6) * 0.016;\n normal = normalize(nn); }')
        .replace('#include <roughnessmap_fragment>',
          '#include <roughnessmap_fragment>\n if(vNz > 0.5) roughnessFactor = clamp(roughnessFactor * vVar.w, 0.02, 0.6);')
        .replace('#include <color_fragment>',
          '#include <color_fragment>\n diffuseColor.rgb *= 0.9 + vVar.w * 0.13;')
        .replace('#include <clipping_planes_fragment>',
          'float dFlood = length(vLocalPos.xy - uCenter);\n if(dFlood > uRadius) discard;\n #include <clipping_planes_fragment>')
        .replace('#include <emissivemap_fragment>',
          '#include <emissivemap_fragment>\n float band = smoothstep(uRadius - 0.3, uRadius - 0.06, dFlood);\n float sweep = smoothstep(0.75, 0.0, abs(dot(vLocalPos.xy, vec2(0.6428, 0.766)) - uSweep));\n totalEmissiveRadiance += vec3(1.0, 0.6, 0.18) * band * 0.7 + vec3(1.0, 0.8, 0.46) * sweep * 0.9 + vec3(1.0, 0.63, 0.22) * uWake * exp(-dFlood * dFlood * 15.0);');
  };

  const mark = new THREE.Group();
  const plate = new THREE.Mesh(plateGeo, frameMat); plate.castShadow = true; plate.receiveShadow = true;
  const back = new THREE.Mesh(backGeo, backMat); back.castShadow = true;
  const honey = new THREE.Mesh(honeyGeo, honeyMat); honey.castShadow = false;
  mark.add(back, plate, honey);
  mark.position.y = MY;
  scene.add(mark);

  /* ---- the opening: the outline lights itself, then six shots run in from the vertices ---- */
  const SURF = DEPTH / 2 + 0.05, RIMR = R - RIM * 0.5, RIMZ = SURF - 0.02;
  const corner = i => {
    const a = Math.PI / 180 * (60 * i + 90);        /* index 0 is the top vertex */
    return new THREE.Vector3(RIMR * Math.cos(a), RIMR * Math.sin(a), RIMZ);
  };
  class HexCurve extends THREE.Curve {
    getPoint(t, out){
      const o = out || new THREE.Vector3(), u = (t % 1 + 1) % 1, x = u * 6, i = Math.floor(x), f = x - i;
      const a = corner(i % 6), b = corner((i + 1) % 6);
      return o.set(a.x + (b.x - a.x) * f, a.y + (b.y - a.y) * f, RIMZ);
    }
  }
  /* grows from its start and stays lit */
  const rimMat = new THREE.ShaderMaterial({
    uniforms:{uProg:{value:0}, uFade:{value:1}, uCol:{value:new THREE.Color(0xFFC978).multiplyScalar(1.9)}},
    transparent:true, depthWrite:false,
    vertexShader:'varying vec2 vUv;\nvoid main(){ vUv = uv; gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0); }',
    fragmentShader:'uniform float uProg;\nuniform float uFade;\nuniform vec3 uCol;\nvarying vec2 vUv;\n' +
      'void main(){ if(vUv.x > uProg) discard;\n float head = smoothstep(uProg - 0.045, uProg, vUv.x);\n' +
      ' gl_FragColor = vec4(uCol * (1.0 + head * 2.2) * uFade, uFade); }'
  });
  /* a short band that travels: a shot with a tail */
  const spokeMat = new THREE.ShaderMaterial({
    uniforms:{uProg:{value:0}, uFade:{value:1}, uLen:{value:0.34},
      uCol:{value:new THREE.Color(0xFFE2AE).multiplyScalar(1.9)}},
    transparent:true, depthWrite:false,
    vertexShader:'varying vec2 vUv;\nvoid main(){ vUv = uv; gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0); }',
    fragmentShader:'uniform float uProg;\nuniform float uFade;\nuniform float uLen;\nuniform vec3 uCol;\nvarying vec2 vUv;\n' +
      'void main(){ float d = uProg - vUv.x;\n if(d < 0.0 || d > uLen) discard;\n' +
      ' float tail = 1.0 - d / uLen;\n float head = smoothstep(0.62, 1.0, tail);\n' +
      ' gl_FragColor = vec4(uCol * (0.3 + tail * tail * 0.9 + head * 2.4) * uFade, uFade * (0.18 + tail * tail * 0.82)); }'
  });
  const rimTube = new THREE.Mesh(new THREE.TubeGeometry(new HexCurve(), 300, 0.05, 10, true), rimMat);
  const spokeGeos = [];
  for(let i = 0; i < 6; i++){
    const a = corner(i), b = new THREE.Vector3(0, 0, RIMZ + 0.03);
    a.z = RIMZ + 0.03;
    spokeGeos.push(new THREE.TubeGeometry(new THREE.LineCurve3(a, b), 24, 0.035, 8, false));
  }
  const spokes = new THREE.Mesh(THREE.mergeGeometries(spokeGeos, false), spokeMat);
  rimTube.renderOrder = 3; spokes.renderOrder = 3;
  rimTube.visible = spokes.visible = false;
  mark.add(rimTube, spokes);

  /* ---- post ---- */
  const rt = new THREE.WebGLRenderTarget(1, 1, {type:THREE.HalfFloatType, samples:8});
  const composer = new THREE.EffectComposer(renderer, rt);
  composer.addPass(new THREE.RenderPass(scene, cam));
  const gtao = new THREE.GTAOPass(scene, cam, 1, 1);
  gtao.output = THREE.GTAOPass.OUTPUT.Default;
  gtao.updateGtaoMaterial({radius:0.62, distanceExponent:1.2, thickness:0.85, scale:1.9,
    samples:16, distanceFallOff:1, screenSpaceRadius:false});
  gtao.updatePdMaterial({lumaPhi:10, depthPhi:2, normalPhi:3, radius:4, radiusExponent:1, rings:2, samples:8});
  gtao.enabled = false;
  composer.addPass(gtao);
  const bloom = new THREE.UnrealBloomPass(new THREE.Vector2(800, 700), 0.2, 0.7, 0.95);
  composer.addPass(bloom);
  const bokeh = new THREE.BokehPass(scene, cam, {focus:12.4, aperture:0.0042, maxblur:0.016});
  composer.addPass(bokeh);
  composer.addPass(new THREE.OutputPass());

  function size(){
    const w = stage.clientWidth || 800, h = stage.clientHeight || 600;
    renderer.setSize(w, h, false);
    composer.setSize(w, h);
    cam.aspect = w / h; cam.updateProjectionMatrix();
  }

  const clamp01 = x => x < 0 ? 0 : x > 1 ? 1 : x;
  const seg = (p, a, b) => clamp01((p - a) / (b - a));
  const smooth = x => x * x * (3 - 2 * x);
  const MAXR = R + CELL;

  /* the timeline, as fractions of DUR */
  const T = {
    lap:   [0,   .30],    /* the light runs the outline */
    shots: [.31, .46],    /* six shots from the vertices to the middle */
    flash: [.40, .56],    /* the middle cell lights from inside */
    flood: [.43, .86],    /* honey spreads outward from that cell */
    dolly: [.46, .90],    /* camera pulls back */
    wave:  [.87, .97]     /* a sweep of light across every filled cell */
  };
  const Z0 = 9.9, Z1 = 12.4;

  function apply(p){
    const fit = cam.aspect < 1 ? 1 / cam.aspect : 1;   /* keep the mark framed in any window */
    const d = smooth(seg(p, T.dolly[0], T.dolly[1]));
    const z = (Z0 + (Z1 - Z0) * d) * fit;
    cam.position.set(Math.sin(p * 0.6) * 0.9 * d, MY + 0.05 + 0.75 * d, z);
    cam.lookAt(0, MY, 0);
    const back = z - z / fit;                          /* a tall window has its camera further away */
    scene.fog.near = 15 + back; scene.fog.far = 27 + back;
    mark.rotation.y = (1 - d) * 0.06 + (0.3 - Math.sin(p * 1.2) * 0.06) * d;
    mark.rotation.x = -0.09 * d;

    /* wet and sharp while close, a calm soft sheen once the camera settles */
    honeyMat.roughness = 0.1 + d * 0.21;
    honeyMat.clearcoat = 0.7 - d * 0.5;
    honeyMat.clearcoatRoughness = 0.07 + d * 0.23;
    uDome.value = 1 - d * 0.5;

    uRadius.value = Math.pow(seg(p, T.flood[0], T.flood[1]), 0.82) * (MAXR + 0.6);

    const lap = seg(p, T.lap[0], T.lap[1]), into = seg(p, T.shots[0], T.shots[1]);
    const outSpoke = 1 - smooth(seg(p, 0.47, 0.55));
    const outRim = 1 - smooth(seg(p, 0.54, 0.76));
    rimTube.visible = lap > 0 && outRim > 0.01;
    spokes.visible = into > 0 && into < 1 && outSpoke > 0.01;
    rimMat.uniforms.uProg.value = smooth(lap) * 1.001;
    rimMat.uniforms.uFade.value = outRim;
    spokeMat.uniforms.uProg.value = (into * into * 0.35 + into * 0.65) * (1 + spokeMat.uniforms.uLen.value);
    spokeMat.uniforms.uFade.value = outSpoke;

    uWake.value = Math.sin(Math.PI * seg(p, T.flash[0], T.flash[1])) * 1.15;

    /* the occlusion pass reads the full comb, so it only blends in once every cell is filled */
    const ao = smooth(seg(p, 0.64, 0.9));
    gtao.enabled = ao > 0.01;
    gtao.blendIntensity = ao * 0.95;

    const sw = seg(p, T.wave[0], T.wave[1]);
    uSweep.value = sw > 0 && sw < 1 ? (-MAXR * 1.5 + sw * MAXR * 3) : -99;
    const wave = Math.sin(Math.PI * sw);
    renderer.toneMappingExposure = 0.96 + wave * 0.14;
    bloom.strength = 0.2 + wave * 0.28;
    bokeh.uniforms['focus'].value = z;
    bokeh.uniforms['maxblur'].value = 0.004 + (1 - d) * 0.022;
  }

  addEventListener('resize', size);
  size();
  let gone = false;
  const show = p => { apply(p); composer.render(); };
  return {
    show,
    // The first time Kandoo opens on a Mac, the graphics card needs some seconds to make its programs, and
    // the page stands still for each. One pass at a time lets a click in between. Later opens take no time.
    async ready(){
      apply(.7);
      await renderer.compileAsync(scene, cam);
      const all = composer.passes;
      for(let n = 1; n <= all.length && !gone; n++){
        all.forEach((pass, i) => pass.enabled = i < n);
        composer.render();
        await new Promise(r => setTimeout(r, 20));
      }
      if(!gone) for(const p of [.38, .1, 0]) show(p);
    },
    drop(){ gone = true; removeEventListener('resize', size); renderer.dispose(); renderer.forceContextLoss(); }
  };
}

// busy says whether there is something to wait for, urgent whether the user has to see the page now, word what the
// waiting is called. A phone has the film in its page already, see phone/index.html, and it plays before this is loaded.
export async function splash({busy, urgent, word}){
  const bars = [...document.querySelectorAll('meta[name=theme-color]')].map(m => [m, m.dataset.then || m.content]); // the edge of a phone
  const light = () => bars.forEach(([m, was]) => m.content = was);
  let el = document.querySelector('.splash.film');
  const video = el?.querySelector('video');
  if(matchMedia('(prefers-reduced-motion: reduce)').matches || document.hidden || el && !el.getClientRects().length){ el?.remove(); return light(); }
  if(!el){
    el = document.createElement('div');
    el.className = 'splash'; el.setAttribute('aria-hidden', 'true');
    el.innerHTML = '<svg viewBox="0 0 34 39"><path d="M17 1 32.6 10v18L17 37 1.4 28V10Z"/></svg><canvas></canvas>';
    document.body.append(el);
  }
  el.style.setProperty('--dur', DUR + 's');
  el.insertAdjacentHTML('beforeend', '<div><b>کندو</b><i>KANDOO</i></div><p></p>');
  bars.forEach(([m]) => m.content = '#36343A');
  let over = false, scene, runs = false, played = false, gone = 0; // gone: the seconds of the film that are over
  const end = () => {
    if(over) return;
    over = true; clearInterval(watch); removeEventListener('keydown', end); el.classList.add('off');
    light();
    setTimeout(() => { el.remove(); scene?.drop(); }, 400);
  };
  const watch = setInterval(() => (urgent() || played && !busy()) && end(), 200);
  el.addEventListener('click', end);
  addEventListener('keydown', end);
  setTimeout(end, 20000); // whatever happens, nobody waits behind it
  setTimeout(() => runs || end(), 4000); // a phone on a slow line gets the film the next time
  try {
    if(video){
      if(!video.ended) await video.play(); // refused by a phone that saves its battery
      gone = video.currentTime;
      el.style.setProperty('--gone', gone + 's');
    } else {
      const THREE = await import('./vendor/three.js');
      await new Promise(r => setTimeout(r, 60)); // the sign of waiting gets on the screen before the work starts
      if(over) return;
      scene = build(THREE, el.querySelector('canvas'), el);
      await scene.ready();
    }
    if(over) return;
  } catch(e){ console.warn('splash', e); return end(); } // without a picture the window just opens
  runs = true;
  el.classList.add('go');
  const t0 = performance.now();
  if(scene) requestAnimationFrame(function frame(now){
    if(over) return;
    const p = Math.min(1, Math.max(0, (now - t0) / (DUR * 1000)));
    scene.show(p);
    if(p < 1) requestAnimationFrame(frame);
  });
  setTimeout(() => { // by the clock: a covered window draws no frames
    if(!busy()) return end();
    played = true;
    el.querySelector('p').textContent = word(); el.classList.add('late');
    setTimeout(end, MORE * 1000);
  }, (DUR + REST - gone) * 1000);
}
