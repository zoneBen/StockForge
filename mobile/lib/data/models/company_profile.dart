import 'json_utils.dart';

/// `GET /api/v1/company` payload.
class CompanyProfile {
  const CompanyProfile({
    required this.name,
    this.shortName,
    this.address,
    this.phone,
    this.email,
    this.taxNo,
    this.bankName,
    this.bankAccount,
    this.website,
    this.updatedAt,
  });

  final String name;
  final String? shortName;
  final String? address;
  final String? phone;
  final String? email;
  final String? taxNo;
  final String? bankName;
  final String? bankAccount;
  final String? website;
  final String? updatedAt;

  factory CompanyProfile.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return CompanyProfile(
      name: asJsonString(map['name']),
      shortName: asJsonStringOrNull(map['short_name']),
      address: asJsonStringOrNull(map['address']),
      phone: asJsonStringOrNull(map['phone']),
      email: asJsonStringOrNull(map['email']),
      taxNo: asJsonStringOrNull(map['tax_no']),
      bankName: asJsonStringOrNull(map['bank_name']),
      bankAccount: asJsonStringOrNull(map['bank_account']),
      website: asJsonStringOrNull(map['website']),
      updatedAt: asJsonStringOrNull(map['updated_at']),
    );
  }
}

/// Editable company fields sent by `PUT /api/v1/company`.
class CompanyProfileInput {
  const CompanyProfileInput({
    required this.name,
    this.shortName = '',
    this.address = '',
    this.phone = '',
    this.email = '',
    this.taxNo = '',
    this.bankName = '',
    this.bankAccount = '',
    this.website = '',
  });

  final String name;
  final String shortName;
  final String address;
  final String phone;
  final String email;
  final String taxNo;
  final String bankName;
  final String bankAccount;
  final String website;

  Map<String, dynamic> toJson() => <String, dynamic>{
    'name': name,
    'short_name': shortName,
    'address': address,
    'phone': phone,
    'email': email,
    'tax_no': taxNo,
    'bank_name': bankName,
    'bank_account': bankAccount,
    'website': website,
  };
}
