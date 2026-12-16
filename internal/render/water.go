package render

const waterVertexShader = `#version 330
in vec3 vertexPosition;
uniform mat4 mvp;
out vec2 uv;
void main() {
    uv = vertexPosition.xz * 2.0;
    gl_Position = mvp * vec4(vertexPosition, 1.0);
}`

const waterFragmentShader = `#version 330
in vec2 uv;
uniform float seconds;
out vec4 finalColor;
void main() {
    float t = seconds;
    float r = length(uv);
    vec2 p = uv + 0.065 * sin(uv.yx * 5.0 + vec2(t, -0.8*t));
    float ripple = sin(17.0 * length(p) - 2.6*t);
    float waves = sin(8.0*p.x + 12.0*p.y + 1.4*t)
                + sin(16.0*p.y - 5.0*p.x - 1.7*t) + 0.65*ripple;
    vec2 q = p + 0.036*sin(18.0*p.yx + vec2(-t,1.3*t)) + 0.025*waves;
    float fine = sin(27.0*q.x + 36.0*q.y - t) + sin(62.0*q.y + 2.0*t);
    float light = 0.5 + 0.07*waves + 0.04*fine - 0.23*uv.y;
    vec3 pool = mix(vec3(0.02,0.17,0.25), vec3(0.12,0.7,0.69), light);
    float glint = smoothstep(1.55,2.5,waves + 0.65*fine);
    pool += vec3(0.65,0.8,0.83)*glint;
    float crest = abs(sin(12.0*length(q) - 1.8*t));
    pool += vec3(0.15,0.33,0.31)*(1.0-smoothstep(0.0,0.32,crest))*max(0.0,light);
    pool *= 1.0 - 0.64*smoothstep(0.76,0.97,r);
    finalColor = vec4(pool * 0.92, 0.78 + 0.12 * glint);
}`
