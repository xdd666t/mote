export interface ColorAdjustParams {
  exposure: number;    // -100..100
  brightness: number;  // -100..100
  contrast: number;    // -100..100
  saturation: number;  // -100..100
  vibrance: number;    // -100..100
  temperature: number; // -100..100
  tint: number;        // -100..100
  highlights: number;  // -100..100
  shadows: number;     // -100..100
  sharpen: number;     // 0..100
  vignette: number;    // 0..100
  grain: number;       // 0..100
}

export const DEFAULT_COLOR_PARAMS: ColorAdjustParams = {
  exposure: 0,
  brightness: 0,
  contrast: 0,
  saturation: 0,
  vibrance: 0,
  temperature: 0,
  tint: 0,
  highlights: 0,
  shadows: 0,
  sharpen: 0,
  vignette: 0,
  grain: 0,
};

export interface FilmPreset {
  id: string;
  label: string;
  params: Partial<ColorAdjustParams>;
}

export const FILM_PRESETS: readonly FilmPreset[] = [
  { id: "reset", label: "原图无滤镜", params: {} },
  { id: "portra", label: "Kodak Portra", params: { exposure: 8, contrast: -6, saturation: 10, temperature: 16, highlights: -14, shadows: 18, grain: 10 } },
  { id: "velvia", label: "Fuji Velvia", params: { contrast: 20, saturation: 28, vibrance: 22, temperature: -4, shadows: -8, sharpen: 15 } },
  { id: "airy", label: "日系空气感", params: { exposure: 14, brightness: 6, contrast: -14, saturation: -10, temperature: -12, shadows: 26, highlights: -10 } },
  { id: "bw-film", label: "黑白胶片", params: { saturation: -100, contrast: 28, shadows: -10, highlights: 8, grain: 22, vignette: 20 } },
  { id: "teal-orange", label: "电影青橙", params: { contrast: 18, saturation: 14, temperature: 14, tint: -16, shadows: -12, vignette: 24 } },
  { id: "cyber", label: "赛博霓虹", params: { contrast: 26, saturation: 32, temperature: -24, tint: 24, vibrance: 20, vignette: 28 } },
  { id: "vintage", label: "复古暖调", params: { exposure: 4, contrast: -8, saturation: -14, temperature: 28, tint: 8, vignette: 30, grain: 18 } },
  { id: "nordic", label: "北欧冷调", params: { exposure: 4, contrast: 12, saturation: -18, temperature: -22, highlights: -6, sharpen: 12 } },
  { id: "soft", label: "柔光人像", params: { exposure: 10, contrast: -12, vibrance: 14, temperature: 10, shadows: 22, highlights: -18 } },
];

const VERT_SRC = `#version 300 es
in vec2 a_pos;
out vec2 v_uv;
void main() {
  v_uv = a_pos * 0.5 + 0.5;
  v_uv.y = 1.0 - v_uv.y;
  gl_Position = vec4(a_pos, 0.0, 1.0);
}`;

const FRAG_SRC = `#version 300 es
precision highp float;
in vec2 v_uv;
out vec4 outColor;
uniform sampler2D u_tex;
uniform vec2 u_texel;
uniform float u_exposure;
uniform float u_brightness;
uniform float u_contrast;
uniform float u_saturation;
uniform float u_vibrance;
uniform float u_temperature;
uniform float u_tint;
uniform float u_highlights;
uniform float u_shadows;
uniform float u_sharpen;
uniform float u_vignette;
uniform float u_grain;

float rand(vec2 co) {
  return fract(sin(dot(co, vec2(12.9898, 78.233))) * 43758.5453);
}

void main() {
  vec4 tex = texture(u_tex, v_uv);
  vec3 col = tex.rgb;

  // Unsharp mask sharpen
  if (u_sharpen > 0.001) {
    vec3 blur = (
      texture(u_tex, v_uv + vec2(u_texel.x, 0.0)).rgb +
      texture(u_tex, v_uv - vec2(u_texel.x, 0.0)).rgb +
      texture(u_tex, v_uv + vec2(0.0, u_texel.y)).rgb +
      texture(u_tex, v_uv - vec2(0.0, u_texel.y)).rgb
    ) * 0.25;
    col = col + (col - blur) * (u_sharpen * 1.4);
  }

  // Exposure & brightness
  col *= pow(2.0, u_exposure * 1.2);
  col += u_brightness * 0.35;

  // Temperature & tint
  col.r += u_temperature * 0.14;
  col.b -= u_temperature * 0.14;
  col.g += u_tint * 0.10;

  // Shadows & highlights tone curve
  float luma = dot(col, vec3(0.2126, 0.7152, 0.0722));
  float shadowMask = pow(1.0 - clamp(luma, 0.0, 1.0), 2.0);
  float highMask = pow(clamp(luma, 0.0, 1.0), 2.0);
  col += shadowMask * u_shadows * 0.32;
  col += highMask * u_highlights * 0.32;

  // Contrast
  float cFactor = (1.0 + u_contrast * 0.85);
  col = (col - 0.5) * max(0.1, cFactor) + 0.5;

  // Vibrance & saturation
  float maxC = max(col.r, max(col.g, col.b));
  float minC = min(col.r, min(col.g, col.b));
  float curSat = maxC - minC;
  float gray = dot(col, vec3(0.2126, 0.7152, 0.0722));
  float vibBoost = u_vibrance * (1.0 - curSat) * 0.8;
  float totalSat = max(0.0, 1.0 + u_saturation + vibBoost);
  col = mix(vec3(gray), col, totalSat);

  // Vignette
  if (u_vignette > 0.001) {
    float dist = distance(v_uv, vec2(0.5));
    float vig = smoothstep(0.32, 0.88, dist);
    col *= 1.0 - vig * u_vignette * 0.72;
  }

  // Film grain
  if (u_grain > 0.001) {
    float n = (rand(v_uv * 997.0) - 0.5) * u_grain * 0.22;
    col += n;
  }

  outColor = vec4(clamp(col, 0.0, 1.0), tex.a);
}`;

function compileShader(gl: WebGL2RenderingContext, type: number, src: string): WebGLShader | null {
  const s = gl.createShader(type);
  if (!s) return null;
  gl.shaderSource(s, src);
  gl.compileShader(s);
  if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) {
    gl.deleteShader(s);
    return null;
  }
  return s;
}

/**
 * 60fps WebGL2 调色渲染器（GPU 不支持 WebGL2 时自动降级 Canvas 2D CSS Filter）。
 */
export function renderColorAdjustedCanvas(
  target: HTMLCanvasElement,
  img: HTMLImageElement,
  params: ColorAdjustParams,
  width: number,
  height: number,
): boolean {
  target.width = width;
  target.height = height;

  const gl = target.getContext("webgl2", { preserveDrawingBuffer: true, premultipliedAlpha: false });
  if (gl) {
    const vs = compileShader(gl, gl.VERTEX_SHADER, VERT_SRC);
    const fs = compileShader(gl, gl.FRAGMENT_SHADER, FRAG_SRC);
    if (vs && fs) {
      const prog = gl.createProgram();
      if (prog) {
        gl.attachShader(prog, vs);
        gl.attachShader(prog, fs);
        gl.linkProgram(prog);
        if (gl.getProgramParameter(prog, gl.LINK_STATUS)) {
          gl.viewport(0, 0, width, height);
          gl.useProgram(prog);

          const buf = gl.createBuffer();
          gl.bindBuffer(gl.ARRAY_BUFFER, buf);
          gl.bufferData(
            gl.ARRAY_BUFFER,
            new Float32Array([-1, -1, 1, -1, -1, 1, -1, 1, 1, -1, 1, 1]),
            gl.STATIC_DRAW,
          );
          const posLoc = gl.getAttribLocation(prog, "a_pos");
          gl.enableVertexAttribArray(posLoc);
          gl.vertexAttribPointer(posLoc, 2, gl.FLOAT, false, 0, 0);

          const tex = gl.createTexture();
          gl.bindTexture(gl.TEXTURE_2D, tex);
          gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
          gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
          gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
          gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
          gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, img);

          gl.uniform2f(gl.getUniformLocation(prog, "u_texel"), 1 / width, 1 / height);
          gl.uniform1f(gl.getUniformLocation(prog, "u_exposure"), params.exposure / 100);
          gl.uniform1f(gl.getUniformLocation(prog, "u_brightness"), params.brightness / 100);
          gl.uniform1f(gl.getUniformLocation(prog, "u_contrast"), params.contrast / 100);
          gl.uniform1f(gl.getUniformLocation(prog, "u_saturation"), params.saturation / 100);
          gl.uniform1f(gl.getUniformLocation(prog, "u_vibrance"), params.vibrance / 100);
          gl.uniform1f(gl.getUniformLocation(prog, "u_temperature"), params.temperature / 100);
          gl.uniform1f(gl.getUniformLocation(prog, "u_tint"), params.tint / 100);
          gl.uniform1f(gl.getUniformLocation(prog, "u_highlights"), params.highlights / 100);
          gl.uniform1f(gl.getUniformLocation(prog, "u_shadows"), params.shadows / 100);
          gl.uniform1f(gl.getUniformLocation(prog, "u_sharpen"), params.sharpen / 100);
          gl.uniform1f(gl.getUniformLocation(prog, "u_vignette"), params.vignette / 100);
          gl.uniform1f(gl.getUniformLocation(prog, "u_grain"), params.grain / 100);

          gl.drawArrays(gl.TRIANGLES, 0, 6);
          gl.deleteTexture(tex);
          gl.deleteBuffer(buf);
          gl.deleteProgram(prog);
          gl.deleteShader(vs);
          gl.deleteShader(fs);
          return true;
        }
      }
    }
  }

  // Fallback Canvas 2D
  const ctx = target.getContext("2d");
  if (!ctx) return false;
  const b = Math.max(0.1, 1 + (params.exposure * 0.6 + params.brightness * 0.5) / 100);
  const c = Math.max(0.1, 1 + params.contrast / 100);
  const s = Math.max(0, 1 + (params.saturation + params.vibrance * 0.5) / 100);
  const sepia = Math.max(0, params.temperature / 250);
  ctx.filter = `brightness(${b}) contrast(${c}) saturate(${s}) sepia(${sepia})`;
  ctx.drawImage(img, 0, 0, width, height);
  ctx.filter = "none";
  return false;
}

export interface HistogramBins {
  r: number[];
  g: number[];
  b: number[];
  luma: number[];
}

export function computeHistogram(canvas: HTMLCanvasElement): HistogramBins {
  const sampleW = Math.min(256, canvas.width);
  const sampleH = Math.max(1, Math.round((canvas.height / Math.max(1, canvas.width)) * sampleW));
  const tmp = document.createElement("canvas");
  tmp.width = sampleW;
  tmp.height = sampleH;
  const ctx = tmp.getContext("2d");
  const r = new Array<number>(64).fill(0);
  const g = new Array<number>(64).fill(0);
  const b = new Array<number>(64).fill(0);
  const luma = new Array<number>(64).fill(0);
  if (!ctx) return { r, g, b, luma };
  ctx.drawImage(canvas, 0, 0, sampleW, sampleH);
  const data = ctx.getImageData(0, 0, sampleW, sampleH).data;
  for (let i = 0; i < data.length; i += 4) {
    const rv = data[i]!;
    const gv = data[i + 1]!;
    const bv = data[i + 2]!;
    const lv = Math.round(0.2126 * rv + 0.7152 * gv + 0.0722 * bv);
    r[rv >> 2]! += 1;
    g[gv >> 2]! += 1;
    b[bv >> 2]! += 1;
    luma[lv >> 2]! += 1;
  }
  return { r, g, b, luma };
}
