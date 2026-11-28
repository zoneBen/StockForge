import 'package:flutter/material.dart';

/// StockForge design tokens.
abstract final class ForgeColors {
  static const Color forgeOrange = Color(0xFF2B5A9C);
  static const Color forgeOrangeSoft = Color(0xFF5B8DEF);
  static const Color steel = Color(0xFF24405F);
  static const Color paper = Color(0xFFF5F7FA);
  static const Color flowBlue = Color(0xFF2B5A9C);
  static const Color ink = Color(0xFF333333);
  static const Color mutedInk = Color(0xFF666666);
  static const Color mist = Color(0xFFE8F0FA);
  static const Color line = Color(0xFFE8E8E8);
}

ThemeData stockForgeLightTheme() {
  final base = ColorScheme.fromSeed(
    seedColor: ForgeColors.forgeOrange,
    brightness: Brightness.light,
  );
  final scheme = base.copyWith(
    primary: ForgeColors.forgeOrange,
    onPrimary: Colors.white,
    primaryContainer: const Color(0xFFD6E4F5),
    onPrimaryContainer: const Color(0xFF1F4478),
    secondary: ForgeColors.steel,
    onSecondary: Colors.white,
    secondaryContainer: ForgeColors.mist,
    onSecondaryContainer: ForgeColors.steel,
    tertiary: ForgeColors.flowBlue,
    onTertiary: Colors.white,
    tertiaryContainer: const Color(0xFFE8F0FA),
    onTertiaryContainer: const Color(0xFF1F4478),
    surface: ForgeColors.paper,
    onSurface: ForgeColors.ink,
    surfaceContainerLowest: const Color(0xFFFFFFFF),
    surfaceContainerLow: const Color(0xFFFFFFFF),
    surfaceContainer: const Color(0xFFF7F9FC),
    surfaceContainerHigh: const Color(0xFFF0F2F5),
    outline: const Color(0xFFAAAAAA),
    outlineVariant: ForgeColors.line,
    error: const Color(0xFFC24B4B),
    onError: Colors.white,
  );
  return _buildTheme(scheme, dark: false);
}

ThemeData stockForgeDarkTheme() {
  final base = ColorScheme.fromSeed(
    seedColor: ForgeColors.forgeOrange,
    brightness: Brightness.dark,
  );
  final scheme = base.copyWith(
    primary: ForgeColors.forgeOrangeSoft,
    onPrimary: const Color(0xFF3A0D00),
    primaryContainer: const Color(0xFF6A230F),
    onPrimaryContainer: const Color(0xFFFFDBCF),
    secondary: const Color(0xFFB8C7D9),
    onSecondary: ForgeColors.steel,
    tertiary: const Color(0xFF8FB3E0),
    onTertiary: const Color(0xFF002F62),
    surface: const Color(0xFF141B22),
    onSurface: const Color(0xFFE9E3D8),
    surfaceContainerLowest: const Color(0xFF10161C),
    surfaceContainerLow: const Color(0xFF18212A),
    surfaceContainer: const Color(0xFF1C252E),
    surfaceContainerHigh: const Color(0xFF232E38),
    outline: const Color(0xFF87929D),
    outlineVariant: const Color(0xFF34404B),
  );
  return _buildTheme(scheme, dark: true);
}

ThemeData _buildTheme(ColorScheme scheme, {required bool dark}) {
  final scaffold = dark ? const Color(0xFF141B22) : ForgeColors.paper;
  final cardColor = scheme.surfaceContainerLowest;
  final border = OutlineInputBorder(
    borderRadius: BorderRadius.circular(6),
    borderSide: BorderSide(color: scheme.outlineVariant),
  );
  return ThemeData(
    useMaterial3: true,
    brightness: scheme.brightness,
    colorScheme: scheme,
    scaffoldBackgroundColor: scaffold,
    textTheme: const TextTheme(
      displaySmall: TextStyle(fontWeight: FontWeight.w800, letterSpacing: -1.2),
      headlineMedium: TextStyle(
        fontWeight: FontWeight.w800,
        letterSpacing: -0.6,
      ),
      headlineSmall: TextStyle(
        fontWeight: FontWeight.w700,
        letterSpacing: -0.3,
      ),
      titleLarge: TextStyle(fontWeight: FontWeight.w700),
      titleMedium: TextStyle(fontWeight: FontWeight.w600),
      labelLarge: TextStyle(fontWeight: FontWeight.w600, letterSpacing: 0.2),
    ),
    appBarTheme: AppBarTheme(
      backgroundColor: scaffold,
      foregroundColor: scheme.onSurface,
      elevation: 0,
      scrolledUnderElevation: 0,
      surfaceTintColor: Colors.transparent,
      centerTitle: false,
      titleTextStyle: TextStyle(
        color: scheme.onSurface,
        fontSize: 18,
        fontWeight: FontWeight.w700,
        letterSpacing: -0.2,
      ),
    ),
    navigationBarTheme: NavigationBarThemeData(
      backgroundColor: cardColor,
      indicatorColor: scheme.primaryContainer,
      height: 72,
      elevation: 0,
      labelTextStyle: WidgetStateProperty.resolveWith((states) {
        final selected = states.contains(WidgetState.selected);
        return TextStyle(
          fontSize: 12,
          fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
          color: selected ? scheme.primary : scheme.onSurfaceVariant,
        );
      }),
    ),
    cardTheme: CardThemeData(
      color: cardColor,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      margin: EdgeInsets.zero,
      clipBehavior: Clip.antiAlias,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(8),
        side: BorderSide(color: scheme.outlineVariant),
      ),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: cardColor,
      contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 16),
      border: border,
      enabledBorder: border,
      focusedBorder: border.copyWith(
        borderSide: BorderSide(color: scheme.primary, width: 2),
      ),
      errorBorder: border.copyWith(borderSide: BorderSide(color: scheme.error)),
      focusedErrorBorder: border.copyWith(
        borderSide: BorderSide(color: scheme.error, width: 2),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        minimumSize: const Size.fromHeight(52),
        backgroundColor: scheme.primary,
        foregroundColor: scheme.onPrimary,
        textStyle: const TextStyle(fontWeight: FontWeight.w700, fontSize: 16),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(6)),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        minimumSize: const Size(44, 44),
        foregroundColor: scheme.onSurface,
        side: BorderSide(color: scheme.outlineVariant),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(6)),
      ),
    ),
    dividerTheme: DividerThemeData(
      color: scheme.outlineVariant,
      thickness: 1,
      space: 1,
    ),
    snackBarTheme: SnackBarThemeData(
      behavior: SnackBarBehavior.floating,
      backgroundColor: scheme.inverseSurface,
      contentTextStyle: TextStyle(color: scheme.onInverseSurface),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(6)),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: cardColor,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(24)),
    ),
  );
}
