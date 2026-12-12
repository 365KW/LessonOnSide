#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

fn main() {
    lessononside_shell::run(tauri::generate_context!(), true)
        .expect("error while running the LessonOnSide teacher client");
}
