#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

fn main() {
    lessononside_shell::run(tauri::generate_context!(), false)
        .expect("error while running the LessonOnSide student client");
}
