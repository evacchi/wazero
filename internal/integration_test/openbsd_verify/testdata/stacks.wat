;; Each export makes the engine allocate stacks in a different way.
(module
  (import "host" "snapshot" (func $snapshot))
  (import "host" "restore" (func $restore))
  (tag $e)

  ;; Enters a try_table that never throws.
  (func (export "try")
    block $h
      try_table (catch_all $h)
      end
    end)

  ;; Enters a try_table, then restores its checkpoint.
  (func (export "catch")
    block $h
      try_table (catch_all $h)
        throw $e
      end
    end)

  (func (export "snapshot") call $snapshot)
  (func (export "restore") call $restore)

  ;; Recurses deep enough to outgrow the initial stack.
  (func $recurse (param $depth i32) (result i32)
    local.get $depth
    i32.eqz
    if
      i32.const 0
      return
    end
    local.get $depth
    i32.const 1
    i32.sub
    call $recurse
    i32.const 1
    i32.add)
  (func (export "grow")
    i32.const 1000
    call $recurse
    drop)

  (func (export "plain"))
)
