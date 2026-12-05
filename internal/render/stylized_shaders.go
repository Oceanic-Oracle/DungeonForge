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
out vec3 fragNormal;
out vec2 fragTexCoord;
out vec4 fragColor;
void main() {
    fragWorldPosition = vec3(matModel * vec4(vertexPosition, 1.0));
    fragNormal = normalize(vec3(matNormal * vec4(vertexNormal, 0.0)));
    fragTexCoord = vertexTexCoord;
    fragColor = vertexColor;
    gl_Position = mvp * vec4(vertexPosition, 1.0);
}`

const styledFragmentShader = `#version 330
in vec3 fragWorldPosition;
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
uniform vec3 torchPositions[4];
uniform vec3 torchColors[4];
uniform int useNormalMap;
uniform float specularStrength;
out vec4 finalColor;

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
    vec4 lightSpace = lightMatrix * vec4(fragWorldPosition + normal * 0.02, 1.0);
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
    vec4 texel = texture(texture0, fragTexCoord);
    vec3 albedo = colDiffuse.rgb * fragColor.rgb * texel.rgb;
    vec3 normal = mappedNormal(fragNormal);
    vec3 viewDirection = normalize(viewPos - fragWorldPosition);
    vec3 keyDirection = normalize(-lightDirection);
    float keyDiffuse = max(dot(normal, keyDirection), 0.0);
    float shadow = keyShadow(normal, keyDirection);
    float keySpecular = pow(max(dot(normal, normalize(keyDirection + viewDirection)), 0.0), 24.0) * specularStrength;
    vec3 lighting = vec3(0.22, 0.25, 0.32) + lightColor * keyDiffuse * shadow;
    vec3 color = albedo * lighting + lightColor * keySpecular * 0.18 * shadow;
    float rim = pow(1.0 - max(dot(normal, viewDirection), 0.0), 3.0);
    color += albedo * lightColor * rim * 0.16;
    for (int i = 0; i < 4; i++) {
        if (i >= torchCount) break;
        vec3 delta = torchPositions[i] - fragWorldPosition;
        float distanceToLight = length(delta);
        vec3 direction = delta / max(distanceToLight, 0.001);
        float attenuation = max(1.0 - distanceToLight / 8.0, 0.0);
        attenuation *= attenuation;
        float diffuse = max(dot(normal, direction), 0.0);
        float specular = pow(max(dot(normal, normalize(direction + viewDirection)), 0.0), 18.0) * specularStrength;
        color += (albedo * diffuse + vec3(specular * 0.12)) * torchColors[i] * attenuation;
    }
    float viewDistance = length(viewPos - fragWorldPosition);
    float fog = 1.0 - exp(-fogDensity * fogDensity * viewDistance * viewDistance);
    fog = clamp(fog, 0.0, 0.82);
    color = mix(color, fogColor, fog);
    finalColor = vec4(color, colDiffuse.a * fragColor.a * texel.a);
}`

const shadowVertexShader = `#version 330
in vec3 vertexPosition;
uniform mat4 mvp;
void main() {
    gl_Position = mvp * vec4(vertexPosition, 1.0);
}`

const shadowFragmentShader = `#version 330
out vec4 finalColor;
void main() {
    finalColor = vec4(1.0);
}`
