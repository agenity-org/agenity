//! Runs a reading model. Numbers go in and numbers come out: it is built as WebAssembly that asks for nothing from
//! outside, so it knows no file, no network and no clock. What a picture is and what a letter is, Go knows.
//!
//! It is called by one thread at a time: such a program has only one.

use std::cell::RefCell;

use rten::{Model, ModelOptions};
use rten_tensor::prelude::*;
use rten_tensor::{NdTensorView, Tensor};

#[derive(Default)]
struct All {
    models: Vec<Model>,
    input: Vec<f32>,
    output: Vec<f32>,
    shape: Vec<u32>,
    error: String,
}

thread_local! {
    static ALL: RefCell<All> = RefCell::default();
}

/// Makes room for so many numbers of four bytes and says where it is. The next call takes it away.
#[unsafe(no_mangle)]
pub extern "C" fn room(numbers: usize) -> *mut f32 {
    ALL.with_borrow_mut(|all| {
        all.input = vec![0.0; numbers];
        all.input.as_mut_ptr()
    })
}

/// Takes the model whose bytes lie in the room. It gives its number, or -1.
#[unsafe(no_mangle)]
pub extern "C" fn load(bytes: usize) -> i32 {
    ALL.with_borrow_mut(|all| {
        let content: Vec<u8> = all.input.iter().flat_map(|n| n.to_ne_bytes()).take(bytes).collect();
        all.input = Vec::new();
        match ModelOptions::with_all_ops().prepack_weights(true).load(content) {
            Ok(model) => {
                all.models.push(model);
                all.models.len() as i32 - 1
            }
            Err(e) => {
                all.error = e.to_string();
                -1
            }
        }
    })
}

/// Shows a model the picture in the room: three layers of these measures, one after the other. It gives how many
/// numbers the answer has, or -1.
#[unsafe(no_mangle)]
pub extern "C" fn run(model: usize, height: usize, width: usize) -> i32 {
    ALL.with_borrow_mut(|all| {
        let picture = NdTensorView::from_data([1, 3, height, width], &all.input[..3 * height * width]);
        let answer = all.models[model]
            .run_one(picture.into(), None)
            .map_err(|e| e.to_string())
            .and_then(|v| Tensor::<f32>::try_from(v).map_err(|e| e.to_string()));
        match answer {
            Ok(answer) => {
                all.shape = answer.shape().iter().map(|&n| n as u32).collect();
                all.output = answer.to_vec();
                all.output.len() as i32
            }
            Err(e) => {
                all.error = e;
                -1
            }
        }
    })
}

/// Leaves of an answer only what is likeliest at each step: which one it is, and how likely. It gives how many steps.
/// A reading model says for each step how likely each of 18,000 letters is.
#[unsafe(no_mangle)]
pub extern "C" fn best() -> u32 {
    ALL.with_borrow_mut(|all| {
        let letters = all.shape.last().map_or(1, |&n| n.max(1) as usize);
        let best: Vec<f32> = all
            .output
            .chunks_exact(letters)
            .flat_map(|step| {
                let (which, likely) = step.iter().enumerate().fold((0, f32::MIN), |b, (i, &p)| if p > b.1 { (i, p) } else { b });
                [which as f32, likely]
            })
            .collect();
        all.output = best;
        all.output.len() as u32 / 2
    })
}

/// Where the answer lies.
#[unsafe(no_mangle)]
pub extern "C" fn answer() -> *const f32 {
    ALL.with_borrow(|all| all.output.as_ptr())
}

/// One measure of the answer, 0 when it has no more.
#[unsafe(no_mangle)]
pub extern "C" fn measure(which: usize) -> u32 {
    ALL.with_borrow(|all| all.shape.get(which).copied().unwrap_or(0))
}

/// Where the words of the last error lie.
#[unsafe(no_mangle)]
pub extern "C" fn error() -> *const u8 {
    ALL.with_borrow(|all| all.error.as_ptr())
}

/// How many bytes they have.
#[unsafe(no_mangle)]
pub extern "C" fn error_length() -> usize {
    ALL.with_borrow(|all| all.error.len())
}
