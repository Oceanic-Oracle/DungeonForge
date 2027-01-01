package render

const styledVertexShader = `#version 330
in vec3 vertexPosition;
in vec2 vertexTexCoord;
in vec3 vertexNormal;
in vec4 vertexColor;
uniform mat4 mvp;
uniform mat4 matModel;
uniform mat4 matNormal;
out vec3 fragWorldPosition;
out vec3 localPosition;
out vec3 fragNormal;
out vec2 fragTexCoord;
out vec4 fragColor;
void main() {
    fragWorldPosition = vec3(matModel * vec4(vertexPosition, 1.0));
    localPosition = vertexPosition;
    fragNormal = normalize(vec3(matNormal * vec4(vertexNormal, 0.0)));
    fragTexCoord = vertexTexCoord;
    fragColor = vertexColor;
    gl_Position = mvp * vec4(vertexPosition, 1.0);
}`

const styledFragmentShader = `#version 330
in vec3 fragWorldPosition;
` + roomDarknessGLSL + masonryGLSL + stainGLSL + localLightGLSL + foregroundRevealGLSL + heroRimGLSL + `
in vec3 localPosition;
in vec3 fragNormal;
in vec2 fragTexCoord;
in vec4 fragColor;
uniform sampler2D texture0;
uniform sampler2D texture1;
uniform sampler2D shadowMap;
uniform mat4 lightMatrix;
uniform int shadowsEnabled;
uniform float shadowTexelSize;
uniform vec4 colDiffuse;
uniform vec3 viewPos;
uniform vec3 lightDirection;
uniform vec3 lightColor;
uniform vec3 fogColor;
uniform float fogDensity;
uniform int torchCount;
uniform vec3 torchPositions[TORCH_CAPACITY];
uniform vec3 torchColors[TORCH_CAPACITY];
uniform int useNormalMap;
uniform float specularStrength;
uniform float actorLight;
uniform float swarmGlow;
uniform float armorHeat;
uniform float armorTime;
uniform float ghost;
out vec4 finalColor;

float grain(vec2 p) {
    vec3 a = fract(p.xyx * vec3(.1031, .11369, .13787));
    a += dot(a, a.yzx + 19.19);
    return fract((a.x + a.y) * a.z);
}
float noiseAt(vec2 p) {
    vec2 i = floor(p), t = fract(p);
    t = t*t*(3.0-2.0*t);
    return mix(mix(grain(i),grain(i+vec2(1,0)),t.x),
               mix(grain(i+vec2(0,1)),grain(i+vec2(1,1)),t.x),t.y);
}

vec3 mappedNormal(vec3 baseNormal) {
    if (useNormalMap == 0) return baseNormal;
    vec3 tangentNormal = texture(texture1, fragTexCoord).xyz * 2.0 - 1.0;
    vec3 q0 = dFdx(fragWorldPosition);
    vec3 q1 = dFdy(fragWorldPosition);
    vec2 st0 = dFdx(fragTexCoord);
    vec2 st1 = dFdy(fragTexCoord);
    vec3 n = normalize(baseNormal);
    vec3 t = normalize(q0 * st1.t - q1 * st0.t);
    vec3 b = -normalize(cross(n, t));
    return normalize(mat3(t, b, n) * tangentNormal);
}

float keyShadow(vec3 normal, vec3 keyDirection) {
    if (shadowsEnabled == 0) return 1.0;
    vec4 lightSpace = lightMatrix * vec4(fragWorldPosition + normal * 0.012, 1.0);
    vec3 projected = lightSpace.xyz / lightSpace.w;
    projected = projected * 0.5 + 0.5;
    if (projected.z > 1.0 || projected.z < 0.0 || projected.x < 0.0 || projected.x > 1.0 || projected.y < 0.0 || projected.y > 1.0) return 1.0;
    float bias = max(0.000035 * (1.0 - dot(normal, keyDirection)), 0.000015);
    float visibility = 0.0;
    for (int x = -1; x <= 1; x++) {
        for (int y = -1; y <= 1; y++) {
            vec2 offset = vec2(float(x), float(y)) * shadowTexelSize;
            float depth = texture(shadowMap, projected.xy + offset).r;
            visibility += projected.z - bias > depth ? 0.28 : 1.0;
        }
    }
    return visibility / 9.0;
}

void main() {
    if (foregroundHidden(localPosition.x)) discard;
    if (ghost > 0.5) { finalColor = vec4(vec3(0.82 + 0.18 * abs(normalize(fragNormal).y)),0.55); return; }
    vec4 texel = texture(texture0, fragTexCoord);
    vec3 albedo = stained(regionalStone(colDiffuse.rgb * fragColor.rgb * texel.rgb,fragNormal));
    vec3 normal = mappedNormal(fragNormal);
    // Sample armour in joint space so that the patina follows the animation.
    vec3 samplePos = mix(fragWorldPosition,localPosition*3.1,actorLight);
    // Keep the grain on the same spot when a floor slab rises.
    float relief = stoneRegions.x > .5 && fragNormal.y > .55 ? 0. : samplePos.y;
    vec2 p = samplePos.xz + relief * vec2(.64,1.31);
    float footprint = length(fwidth(p));
    float graininess = mix(noiseAt(p*93.0),.5,smoothstep(.004,.023,footprint));
    float pits = mix(noiseAt(p*31.0),.5,smoothstep(.012,.065,footprint));
    float flecks = noiseAt(p*13.0+graininess*.16);
    float rock = .5*noiseAt(p*2.7+flecks*.3)+.25*noiseAt(p*6.3)+.16*flecks+.09*pits;
    float damp = smoothstep(.44,.67,noiseAt(p*.87)*.63+.37*rock);
    float fissure = 1.0-smoothstep(.002,.016,abs(noiseAt(p*1.72+rock*.73+flecks*.07)-.48));
    float rough = clamp(.48+rock*.61+.21*(graininess-.5)+.21*(pits-.5),.21,1.33);
    float stone = 1.0-actorLight;
    albedo *= (rough + .16*actorLight) * (1.0 - stone*(damp*.26 + fissure*.26));
    albedo *= mix(vec3(.84,.9,.95),vec3(1.05,.95,.8),smoothstep(.31,.67,rock));
    normal = normalize(normal + vec3(flecks-.5,pits-.5,graininess-.5)*mix(.225,.135,actorLight));
    vec3 viewDirection = normalize(viewPos - fragWorldPosition);
    vec3 keyDirection = normalize(-lightDirection);
    float keyDiffuse = max(dot(normal, keyDirection), 0.0);
    float shadow = keyShadow(normalize(fragNormal), keyDirection);
    float keySpecular = pow(max(dot(normal, normalize(keyDirection + viewDirection)), 0.0), 24.0) * specularStrength;
    vec3 lighting = vec3(0.17, 0.21, 0.265) + lightColor * keyDiffuse * shadow;
    vec3 color = albedo * lighting + lightColor * keySpecular * mix(.1,.31,actorLight) * shadow;
    float wet = stone*damp*smoothstep(.36,.86,normal.y);
    color += wet*vec3(.055,.078,.093)*(.16+.84*pits)*shadow;
    float rim = pow(1.0 - max(dot(normal, viewDirection), 0.0), 3.0);
    color += albedo * lightColor * rim * 0.16;
    // Soft camera-side fill and a cool edge light keep silhouettes visible in shadow.
    float fill = 0.16 + 0.185 * max(dot(viewDirection, normal), 0.0);
    color += actorLight * (albedo * fill * mix(.65,1.0,shadow) + vec3(0.088, 0.112, 0.135) * rim * shadow);
    if (actorLight > 0.5 && fragColor.r > .95 && fragColor.g < .32)
        color += vec3(1.0,.165,.025);
    for (int i = 0; i < torchCount; i++) {
        vec3 delta = torchPositions[i] - fragWorldPosition;
        if (dot(delta, delta) >= 64.0) continue;
        float distanceToLight = length(delta);
        vec3 direction = delta / max(distanceToLight, 0.001);
        float attenuation = max(1.0 - distanceToLight / 8.0, 0.0);
        attenuation *= attenuation;
        float diffuse = max(dot(normal, direction), 0.0);
        float specular = pow(max(dot(normal, normalize(direction + viewDirection)), 0.0), 18.0) * specularStrength;
        color += (albedo * diffuse + vec3(specular * (.25+wet*2.4))) * torchColors[i] * attenuation;
        color += torchColors[i] * .041 * exp(-distanceToLight * .84);
    }
    color += localLight(fragWorldPosition,albedo);
 float viewDistance = length(viewPos - fragWorldPosition);
    float fog = 1.0 - exp(-fogDensity * fogDensity * viewDistance * viewDistance);
    fog = clamp(fog, 0.0, 0.82);
    if (armorHeat > 0.) {
        vec2 flow = vec2(localPosition.x + localPosition.z*.73, localPosition.y)*5.;
        flow.y -= armorTime*2.7;
        float heat = noiseAt(flow + flecks*.48)*.7 + noiseAt(flow*2.37)*.3;
        color += armorHeat * (vec3(1.,.16,.012)*(.13+.72*rim+.66*smoothstep(.43,.75,heat))
            + vec3(1.,.66,.08)*smoothstep(.65,.86,heat));
    }
    if (focusEye.w > 0.5)
        color += focusSilver * heroRim(fragNormal,fragWorldPosition);
    color += swarmGlow * fragColor.rgb * colDiffuse.rgb;
    color = mix(color, fogColor, fog);
    color = max(vec3(0.0),color - .013);
    finalColor = vec4(roomLight(color), colDiffuse.a * fragColor.a * texel.a);
}`

const shadowVertexShader = `#version 330
in vec3 vertexPosition;
uniform mat4 mvp;
uniform mat4 matModel;
out vec3 fragWorldPosition;
void main() {
    fragWorldPosition = vec3(matModel * vec4(vertexPosition,1.0));
    gl_Position = mvp * vec4(vertexPosition, 1.0);
}`

const shadowFragmentShader = `#version 330
in vec3 fragWorldPosition;
` + roomDarknessGLSL + `
out vec4 finalColor;
void main() {
    finalColor = vec4(roomLight(vec3(1.0)),1.0);
}`
