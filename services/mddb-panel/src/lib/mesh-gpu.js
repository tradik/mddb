/**
 * The WebGL2 objects of the 3D view: one shader program and the buffers of
 * one merged scene. Everything here belongs to one GL context and is made
 * again after the context is lost.
 */

/** The most surfaces one scene holds; the shader has one colour and one shift for each. */
export const MAX_SURFACES = 12;

const VERTEX_SHADER = `#version 300 es
layout(location = 0) in vec3 position;
layout(location = 1) in vec3 normal;
layout(location = 2) in uint slot;
uniform mat4 camera;
uniform vec3 offsets[${MAX_SURFACES}];
uniform vec4 colors[${MAX_SURFACES}];
out vec3 worldNormal;
flat out vec4 color;
void main() {
  worldNormal = normal;
  color = colors[slot];
  gl_Position = camera * vec4(position + offsets[slot], 1.0);
}`;

// The light comes from the camera and both sides of a wall are lit alike.
const FRAGMENT_SHADER = `#version 300 es
precision highp float;
in vec3 worldNormal;
flat in vec4 color;
uniform vec3 forward;
out vec4 fragment;
void main() {
  float light = 0.4 + 0.6 * abs(dot(normalize(worldNormal), forward));
  fragment = vec4(color.rgb * light * color.a, color.a);
}`;

function compile(gl, type, source) {
  const shader = gl.createShader(type);
  gl.shaderSource(shader, source);
  gl.compileShader(shader);
  if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) {
    const log = gl.getShaderInfoLog(shader);
    gl.deleteShader(shader);
    throw new Error(`The 3D view's shader does not compile: ${log}`);
  }
  return shader;
}

function link(gl) {
  const vertex = compile(gl, gl.VERTEX_SHADER, VERTEX_SHADER);
  const fragment = compile(gl, gl.FRAGMENT_SHADER, FRAGMENT_SHADER);
  const program = gl.createProgram();
  gl.attachShader(program, vertex);
  gl.attachShader(program, fragment);
  gl.linkProgram(program);
  // Flagged only: the program keeps them until it is deleted itself.
  gl.deleteShader(vertex);
  gl.deleteShader(fragment);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) {
    const log = gl.getProgramInfoLog(program);
    gl.deleteProgram(program);
    throw new Error(`The 3D view's shader does not link: ${log}`);
  }
  return program;
}

/**
 * Makes the GL objects of a view. Throws when the driver refuses the shaders.
 *
 * - `upload(scene)` replaces the geometry (see mergeMeshes).
 * - `sort(indices)` replaces the order of the translucent triangles.
 * - `draw(frame)` draws `{ width, height, background, camera, forward,
 *   offsets, colors, opaque }`: the `opaque` parts first, then the sorted
 *   triangles blended over them. Colours are `[r, g, b, opacity]`, 0 to 1.
 * - `dispose()` frees every object.
 */
export function createMeshGpu(gl) {
  const program = link(gl);
  const uniforms = Object.fromEntries(
    ['camera', 'offsets', 'colors', 'forward'].map((name) => [name, gl.getUniformLocation(program, name)]),
  );
  const vertexArray = gl.createVertexArray();
  const buffers = {
    positions: gl.createBuffer(), normals: gl.createBuffer(), slots: gl.createBuffer(),
    indices: gl.createBuffer(), sorted: gl.createBuffer(),
  };
  let sortedCount = 0;

  gl.bindVertexArray(vertexArray);
  gl.bindBuffer(gl.ARRAY_BUFFER, buffers.positions);
  gl.vertexAttribPointer(0, 3, gl.FLOAT, false, 0, 0);
  gl.bindBuffer(gl.ARRAY_BUFFER, buffers.normals);
  gl.vertexAttribPointer(1, 3, gl.FLOAT, false, 0, 0);
  gl.bindBuffer(gl.ARRAY_BUFFER, buffers.slots);
  gl.vertexAttribIPointer(2, 1, gl.UNSIGNED_BYTE, 0, 0);
  for (const location of [0, 1, 2]) gl.enableVertexAttribArray(location);

  function drawOpaque(parts) {
    gl.disable(gl.BLEND);
    gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, buffers.indices);
    for (const { indexStart, indexEnd } of parts) {
      gl.drawElements(gl.TRIANGLES, indexEnd - indexStart, gl.UNSIGNED_INT, 4 * indexStart);
    }
  }

  function drawSorted() {
    if (sortedCount === 0) return;
    gl.enable(gl.BLEND);
    gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA); // colours are premultiplied
    gl.depthMask(false);
    gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, buffers.sorted);
    gl.drawElements(gl.TRIANGLES, sortedCount, gl.UNSIGNED_INT, 0);
    gl.depthMask(true);
  }

  return {
    upload(scene) {
      for (const name of ['positions', 'normals', 'slots']) {
        gl.bindBuffer(gl.ARRAY_BUFFER, buffers[name]);
        gl.bufferData(gl.ARRAY_BUFFER, scene[name], gl.STATIC_DRAW);
      }
      gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, buffers.indices);
      gl.bufferData(gl.ELEMENT_ARRAY_BUFFER, scene.indices, gl.STATIC_DRAW);
      sortedCount = 0;
    },
    sort(indices) {
      gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, buffers.sorted);
      gl.bufferData(gl.ELEMENT_ARRAY_BUFFER, indices, gl.DYNAMIC_DRAW);
      sortedCount = indices.length;
    },
    draw({ width, height, background, camera, forward, offsets, colors, opaque }) {
      gl.viewport(0, 0, width, height);
      gl.clearColor(...background, 1);
      gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT);
      if (offsets.length === 0) return;
      gl.enable(gl.DEPTH_TEST);
      gl.useProgram(program);
      gl.uniformMatrix4fv(uniforms.camera, false, camera);
      gl.uniform3fv(uniforms.offsets, offsets.flat());
      gl.uniform4fv(uniforms.colors, colors.flat());
      gl.uniform3fv(uniforms.forward, forward);
      drawOpaque(opaque);
      drawSorted();
    },
    dispose() {
      Object.values(buffers).forEach((buffer) => gl.deleteBuffer(buffer));
      gl.deleteVertexArray(vertexArray);
      gl.deleteProgram(program);
    },
  };
}
