import os


def generate_directory_structure(directory, indent_level=0, ignore_list=None):
    """
    Recursively generates a string representing the directory structure.

    Args:
        directory (str): The directory to scan.
        indent_level (int): The current indentation level.
        ignore_list (list): List of directories or files to ignore.

    Returns:
        str: The formatted directory structure.
    """
    if ignore_list is None:
        ignore_list = [
            "__pycache__",
            ".DS_Store",
            "temp",
            "cache",
            ".git",
            ".venv",
            ".vscode",
            ".pytest_cache",
            ".vercel",
            "node_modules",
            "venv",
            "dist",
            "build",
        ]

    structure = ""
    items = sorted(os.listdir(directory))

    for item in items:
        if item in ignore_list or item.startswith("."):
            continue

        item_path = os.path.join(directory, item)

        if os.path.isdir(item_path):
            structure += "│   " * indent_level + f"├── {item}\n"
            structure += generate_directory_structure(
                item_path, indent_level + 1, ignore_list
            )
        else:
            structure += "│   " * indent_level + f"├── {item}\n"

    return structure


def save_directory_structure_to_markdown(output_file):
    """
    Scans the current directory and writes the directory structure to a Markdown file.
    """
    root_dir = "."
    directory_structure = "# Directory Structure\n\n```plaintext\n"
    directory_structure += generate_directory_structure(root_dir)
    directory_structure += "```\n"

    with open(output_file, "w", encoding="utf-8") as file:
        file.write(directory_structure)

    print(f"Directory structure saved to {output_file}")


if __name__ == "__main__":
    save_directory_structure_to_markdown("directory_structure.md")
