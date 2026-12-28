(module
  (func $id32 (param f32) (result f32) local.get 0)
  (func $id64 (param f64) (result f64) local.get 0)
  (func (export "f32") (param $p f32) (result f32)
    local.get $p call $id32 local.set $p
    local.get $p
    local.get $p call $id32
    f32.const 0 i32.const 1 select
    f32.copysign)
  (func (export "f64") (param $p f64) (result f64)
    local.get $p call $id64 local.set $p
    local.get $p
    local.get $p call $id64
    f64.const 0 i32.const 1 select
    f64.copysign))
