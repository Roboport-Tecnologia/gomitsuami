// A cube before stars, traced for each pixel.
precision highp float;

uniform vec4 place;  // The surface's width and height, the time, the glow.
uniform vec4 turn;   // The cube's yaw and pitch.

float hash(vec2 p) { return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453); }

vec3 turned(vec3 v) {
  float a = turn.x, b = turn.y;
  v = vec3(v.x, cos(b) * v.y + sin(b) * v.z, cos(b) * v.z - sin(b) * v.y);
  return vec3(cos(a) * v.x - sin(a) * v.z, v.y, sin(a) * v.x + cos(a) * v.z);
}

vec3 sky(vec2 at) {
  vec2 cell = floor(at * 60.0);
  float star = step(0.985, hash(cell)) * hash(cell + 7.0);
  star *= smoothstep(0.5, 0.0, length(fract(at * 60.0) - 0.5));
  star *= 0.7 + 0.3 * sin(place.z * 2.0 + 40.0 * hash(cell + 3.0));
  return mix(vec3(0.02, 0.01, 0.06), vec3(0.09, 0.03, 0.14), at.y * 0.5 + 0.5) + star;
}

void main() {
  vec2 at = (2.0 * gl_FragCoord.xy - place.xy) / min(place.x, place.y);
  vec3 from = turned(vec3(0.0, 0.0, 4.0));
  vec3 way = turned(normalize(vec3(at, -2.2)));

  // Where the ray enters and leaves the box one unit to each side.
  vec3 inverse = 1.0 / way;
  vec3 near = -inverse * from - abs(inverse);
  vec3 far = -inverse * from + abs(inverse);
  float enter = max(max(near.x, near.y), near.z);
  float leave = min(min(far.x, far.y), far.z);

  vec3 color = sky(at) + vec3(0.5, 0.3, 0.9) * (0.05 + 0.3 * place.w) * exp(-2.0 * length(at));
  if (enter < leave && enter > 0.0) {
    vec3 hit = from + way * enter;
    vec3 normal = -sign(way) * step(near.yzx, near.xyz) * step(near.zxy, near.xyz);
    vec2 face = abs(normal.x) > 0.5 ? hit.yz : abs(normal.y) > 0.5 ? hit.xz : hit.xy;
    float edge = smoothstep(0.86, 0.95, max(abs(face.x), abs(face.y)));
    float tilt = max(dot(normal, -way), 0.0);
    vec3 panel = 0.5 + 0.5 * cos(6.283 * (0.3 * dot(face, face) + 0.5 * tilt + 0.05 * place.z + vec3(0.0, 0.33, 0.67)));
    color = mix(panel * (0.2 + 0.8 * tilt), vec3(1.0, 0.9, 0.7), edge * (0.6 + 0.4 * place.w));
  }
  gl_FragColor = vec4(color, 1.0);
}
